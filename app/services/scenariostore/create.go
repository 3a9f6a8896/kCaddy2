package scenariostore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

// recoverRegistry dispatches a pending op to its recovery. Later stories register
// ops here; a pending op with no entry is cleared.
var recoverRegistry = map[string]func(p Paths, st *storeState) error{}

// mutate runs fn under the exclusive lock, after recovering any pending op and
// materialising the store. The keyed lock is taken exactly once on this
// goroutine; file writes go through atomicfile, which does not take it again.
func (s *Store) mutate(p Paths, fn func(st *storeState) error) error {
	unlock := atomicfile.Lock(atomicfile.Key(p.ConfigPath))
	defer unlock()

	st := readState(p)
	if err := recoverPending(p, &st); err != nil {
		return err
	}
	if err := s.ensureMaterialised(p, &st); err != nil {
		return err
	}
	return fn(&st)
}

// recoverPending dispatches a recorded pending op through recoverRegistry and
// then clears it. An unknown op is cleared without action.
func recoverPending(p Paths, st *storeState) error {
	if st.Pending == nil {
		return nil
	}
	if fn, ok := recoverRegistry[st.Pending.Op]; ok {
		if err := fn(p, st); err != nil {
			return err
		}
	}
	st.Pending = nil
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return err
	}
	return writeState(p, *st)
}

// ensureMaterialised creates the store subdirectories and makes sure an active
// scenario exists, never modifying kcaddy.yaml. It runs only inside a locked
// mutation.
func (s *Store) ensureMaterialised(p Paths, st *storeState) error {
	for _, d := range []string{p.Dir, p.scenariosDir(), p.templatesDir(), p.trashDir()} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	if st.Active != "" && fileExists(p.scenarioPath(st.Active)) {
		return nil
	}
	kdata, err := os.ReadFile(p.ConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			return setActive(p, st, "") // no kcaddy.yaml: leave active empty
		}
		return err
	}
	names, _, err := scanScenarios(p)
	if err != nil {
		return err
	}
	for _, n := range names {
		b, err := os.ReadFile(p.scenarioPath(n))
		if err == nil && bytes.Equal(b, kdata) {
			return setActive(p, st, n)
		}
	}
	// No scenario matches kcaddy.yaml: materialise it under the first free name,
	// never overwriting an existing scenario.
	name := firstFreeName(lowerSet(names))
	if err := atomicfile.WriteExclusive(p.scenarioPath(name), kdata, 0o600); err != nil {
		return err
	}
	return setActive(p, st, name)
}

func setActive(p Paths, st *storeState, name string) error {
	if st.Active == name {
		return nil
	}
	st.Active = name
	return writeState(p, *st)
}

// Create adds a scenario from content, a copy of another scenario, or a seed. It
// never activates the new scenario.
func (s *Store) Create(ctx context.Context, p Paths, in CreateInput) (ScenarioDetail, error) {
	_ = ctx
	var detail ScenarioDetail
	err := s.mutate(p, func(_ *storeState) error {
		d, err := s.create(p, in)
		if err != nil {
			return err
		}
		detail = d
		return nil
	})
	if err != nil {
		return ScenarioDetail{}, err
	}
	return detail, nil
}

func (s *Store) create(p Paths, in CreateInput) (ScenarioDetail, error) {
	name := SanitizeName(in.Name)
	if !validName(name) {
		return ScenarioDetail{}, ErrInvalidName
	}
	if in.Content != nil && in.CopyOf != nil {
		return ScenarioDetail{}, ErrBadRequest
	}

	names, _, err := scanScenarios(p)
	if err != nil {
		return ScenarioDetail{}, err
	}
	if lowerSet(names)[strings.ToLower(name)] {
		return ScenarioDetail{}, ErrNameExists
	}
	if len(names) >= maxScenarios {
		return ScenarioDetail{}, ErrLimitReached
	}

	stored, lr, err := s.sourceBytes(p, in)
	if err != nil {
		return ScenarioDetail{}, err
	}

	if err := atomicfile.WriteExclusive(p.scenarioPath(name), stored, 0o600); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ScenarioDetail{}, ErrNameExists
		}
		return ScenarioDetail{}, err
	}

	pr := project(stored, lr)
	row := ScenarioRow{
		Name:   name,
		SHA256: sha256Hex(stored), SizeBytes: int64(len(stored)),
		Valid: pr.valid, ErrorCount: pr.errorCount, WarningCount: pr.warningCount,
		ObjectCount: pr.objectCount, Description: pr.description,
	}
	if info, err := os.Stat(p.scenarioPath(name)); err == nil {
		mt := info.ModTime().UTC()
		row.Mtime = &mt
	}
	return ScenarioDetail{ScenarioRow: row, Content: string(stored), Issues: pr.issues, ComponentCounts: pr.componentCounts}, nil
}

// sourceBytes resolves the single source of a Create and returns the bytes to
// store with the lint result that describes them.
func (s *Store) sourceBytes(p Paths, in CreateInput) ([]byte, caddyconfig.LintResult, error) {
	switch {
	case in.Content != nil:
		// Lint the original so a doc.control_chars warning surfaces, but store the
		// sanitised bytes. Any error blocks the write.
		lr := caddyconfig.Lint([]byte(*in.Content), caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
		if lr.HasErrors() {
			return nil, caddyconfig.LintResult{}, &ValidationError{Issues: lr.Issues}
		}
		sanitised, _ := SanitizeDocument(*in.Content)
		return []byte(sanitised), lr, nil
	case in.CopyOf != nil:
		src := *in.CopyOf
		if !validName(src) || !fileExists(p.scenarioPath(src)) {
			return nil, caddyconfig.LintResult{}, ErrNotFound
		}
		data, err := os.ReadFile(p.scenarioPath(src))
		if err != nil {
			return nil, caddyconfig.LintResult{}, err
		}
		return data, p.lintContent(data), nil // copied verbatim; lint issues are returned, never blocking
	default:
		seed := []byte(seedContent(SanitizeName(in.Name), p.JailBase))
		return seed, p.lintContent(seed), nil
	}
}

// seedContent is the default scenario body: a comment naming the scenario and a
// paths.root set to the engagement's jail base.
func seedContent(name, jailBase string) string {
	return fmt.Sprintf("# Scenario %q.\npaths:\n  root: %q\n", name, jailBase)
}
