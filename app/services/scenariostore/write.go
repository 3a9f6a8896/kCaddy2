package scenariostore

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"gopkg.in/yaml.v3"
)

// Write-side errors mapped by the HTTP layer to stable store error codes.
var (
	ErrConflict       = errors.New("scenariostore: if-match token mismatch")
	ErrActiveDrift    = errors.New("scenariostore: active scenario and kcaddy.yaml differ")
	ErrScenarioActive = errors.New("scenariostore: scenario is active")
)

// ObjectRef names one scenario object by section and name.
type ObjectRef struct{ Section, Name string }

// SaveResult is the result of Save and Adopt: the new detail, any dropped
// objects, and the trash path of the backed-up previous bytes (empty when none).
type SaveResult struct {
	Detail  ScenarioDetail
	Removed []ObjectRef
	Backup  string
}

// ActivateResult is the result of Activate: the active scenario, its sha and
// size, the trash path of a drifted kcaddy.yaml (when backed up), and warnings.
type ActivateResult struct {
	Active string
	SHA256 string
	Bytes  int64
	Backup string
	Issues []caddyconfig.Issue
}

// ActiveCopyError reports that the scenario file was written but the copy to
// kcaddy.yaml failed. ScenarioSaved is always true: the scenario file is kept
// and the pending record is left for recovery, never rolled back.
type ActiveCopyError struct {
	ScenarioSaved bool
	Err           error
}

func (e *ActiveCopyError) Error() string {
	return "scenariostore: active copy to kcaddy.yaml failed: " + e.Err.Error()
}

func (e *ActiveCopyError) Unwrap() error { return e.Err }

// activeCopyFailpoints holds a per-config-path test hook that, when it returns a
// non-nil error, fails the kcaddy.yaml write of Save/Update. It is keyed by the
// canonical ConfigPath so concurrent tests never interfere. Empty in production.
var activeCopyFailpoints sync.Map

// SetActiveCopyFailpointForTest installs fn as the active-copy write hook for the
// engagement at configPath. When fn returns a non-nil error, the kcaddy.yaml
// write fails, leaving the pending record for recovery. restore removes the hook.
// Test-only seam for the half-written active-copy path.
func SetActiveCopyFailpointForTest(configPath string, fn func() error) (restore func()) {
	key := atomicfile.Key(configPath)
	activeCopyFailpoints.Store(key, fn)
	return func() { activeCopyFailpoints.Delete(key) }
}

func activeCopyFails(configPath string) error {
	v, ok := activeCopyFailpoints.Load(atomicfile.Key(configPath))
	if !ok {
		return nil
	}
	fn, _ := v.(func() error)
	if fn == nil {
		return nil
	}
	return fn()
}

func init() {
	recoverRegistry["save-active"] = recoverSaveActive
	recoverRegistry["activate"] = recoverActivate
	recoverRegistry["adopt"] = recoverAdopt
	recoverRegistry["rename-active"] = recoverRenameActive
}

// readConfig reads kcaddy.yaml. A missing file is (nil, false, nil).
func readConfig(p Paths) (data []byte, exists bool, err error) {
	data, err = os.ReadFile(p.ConfigPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return data, true, nil
}

// writeKcaddy writes the active copy to kcaddy.yaml atomically, honouring the
// per-config test failpoint. It creates the parent directory if needed.
func (s *Store) writeKcaddy(p Paths, data []byte) error {
	if err := activeCopyFails(p.ConfigPath); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.ConfigPath), 0o700); err != nil {
		return err
	}
	return atomicfile.Write(p.ConfigPath, data, 0o600)
}

// commitScenario writes the scenario file and, when active, the kcaddy.yaml copy.
// For the active case it records a save-active pending op first and clears it
// last. A failed second write returns *ActiveCopyError and leaves the pending
// record and the scenario file in place for recovery.
func (s *Store) commitScenario(p Paths, st *storeState, name string, data []byte, active bool) error {
	if active {
		st.Pending = &pendingOp{Op: "save-active", To: name}
		if err := writeState(p, *st); err != nil {
			return err
		}
	}
	if err := atomicfile.Write(p.scenarioPath(name), data, 0o600); err != nil {
		return err
	}
	if active {
		if err := s.writeKcaddy(p, data); err != nil {
			return &ActiveCopyError{ScenarioSaved: true, Err: err}
		}
		st.Pending = nil
		return writeState(p, *st)
	}
	return nil
}

// detail builds the detail of a scenario from its freshly written bytes, under
// the mutation lock, so in_sync reflects the just-written kcaddy.yaml.
func (s *Store) detail(p Paths, name string, data []byte) (ScenarioDetail, error) {
	r, err := resolve(p)
	if err != nil {
		return ScenarioDetail{}, err
	}
	return s.buildReal(p, r, name, data), nil
}

// Save writes whole-file content over an existing scenario, backing up dropped
// objects and, when the scenario is active, the kcaddy.yaml copy as well.
func (s *Store) Save(ctx context.Context, p Paths, name, content, ifMatch string) (SaveResult, error) {
	_ = ctx
	var res SaveResult
	err := s.mutate(p, func(st *storeState) error {
		r, err := s.save(p, st, name, content, ifMatch)
		if err != nil {
			return err
		}
		res = r
		return nil
	})
	if err != nil {
		return SaveResult{}, err
	}
	return res, nil
}

func (s *Store) save(p Paths, st *storeState, name, content, ifMatch string) (SaveResult, error) {
	if !validName(name) {
		return SaveResult{}, ErrNotFound
	}
	old, err := os.ReadFile(p.scenarioPath(name))
	if err != nil {
		if os.IsNotExist(err) {
			return SaveResult{}, ErrNotFound
		}
		return SaveResult{}, err
	}
	if sha256Hex(old) != ifMatch {
		return SaveResult{}, ErrConflict
	}

	active := st.Active == name
	kdata, kExists, err := readConfig(p)
	if err != nil {
		return SaveResult{}, err
	}
	if active && kExists && !bytes.Equal(old, kdata) {
		return SaveResult{}, ErrActiveDrift
	}

	sanitised, _ := SanitizeDocument(content)
	stored := []byte(sanitised)
	lr := caddyconfig.Lint(stored, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
	if lr.HasErrors() {
		return SaveResult{}, &ValidationError{Issues: lr.Issues}
	}

	removed := droppedObjects(old, p, lr.Root)
	var backup string
	if len(removed) > 0 {
		backup, err = s.trashWrite(p, "scenario", name, old)
		if err != nil {
			return SaveResult{}, err
		}
	}

	if err := s.commitScenario(p, st, name, stored, active); err != nil {
		return SaveResult{}, err
	}

	d, err := s.detail(p, name, stored)
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Detail: d, Removed: removed, Backup: backup}, nil
}

// Update is the locked read-modify-write primitive for later stories. It checks
// the token and drift, calls edit with the current bytes, lints the result with
// DocChecksError, and writes the scenario (plus the active copy when active).
func (s *Store) Update(ctx context.Context, p Paths, name, ifMatch string,
	edit func(old []byte) ([]byte, error),
) (ScenarioDetail, error) {
	_ = ctx
	var out ScenarioDetail
	err := s.mutate(p, func(st *storeState) error {
		if !validName(name) {
			return ErrNotFound
		}
		old, err := os.ReadFile(p.scenarioPath(name))
		if err != nil {
			if os.IsNotExist(err) {
				return ErrNotFound
			}
			return err
		}
		if sha256Hex(old) != ifMatch {
			return ErrConflict
		}
		active := st.Active == name
		kdata, kExists, err := readConfig(p)
		if err != nil {
			return err
		}
		if active && kExists && !bytes.Equal(old, kdata) {
			return ErrActiveDrift
		}
		next, err := edit(old)
		if err != nil {
			return err
		}
		lr := caddyconfig.Lint(next, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
		if lr.HasErrors() {
			return &ValidationError{Issues: lr.Issues}
		}
		if err := s.commitScenario(p, st, name, next, active); err != nil {
			return err
		}
		out, err = s.detail(p, name, next)
		return err
	})
	if err != nil {
		return ScenarioDetail{}, err
	}
	return out, nil
}

// Rename renames a scenario, keeping the active pointer and kcaddy.yaml correct.
func (s *Store) Rename(ctx context.Context, p Paths, name, newName, ifMatch string) (ScenarioDetail, error) {
	_ = ctx
	var out ScenarioDetail
	err := s.mutate(p, func(st *storeState) error {
		d, err := s.rename(p, st, name, newName, ifMatch)
		if err != nil {
			return err
		}
		out = d
		return nil
	})
	if err != nil {
		return ScenarioDetail{}, err
	}
	return out, nil
}

func (s *Store) rename(p Paths, st *storeState, name, newName, ifMatch string) (ScenarioDetail, error) {
	if !validName(name) {
		return ScenarioDetail{}, ErrNotFound
	}
	old, err := os.ReadFile(p.scenarioPath(name))
	if err != nil {
		if os.IsNotExist(err) {
			return ScenarioDetail{}, ErrNotFound
		}
		return ScenarioDetail{}, err
	}
	if sha256Hex(old) != ifMatch {
		return ScenarioDetail{}, ErrConflict
	}

	newName = SanitizeName(newName)
	if !validName(newName) {
		return ScenarioDetail{}, ErrInvalidName
	}
	names, _, err := scanScenarios(p)
	if err != nil {
		return ScenarioDetail{}, err
	}
	if !strings.EqualFold(newName, name) {
		if lowerSet(names)[strings.ToLower(newName)] || fileExists(p.scenarioPath(newName)) {
			return ScenarioDetail{}, ErrNameExists
		}
	}

	active := st.Active == name
	kdata, kExists, err := readConfig(p)
	if err != nil {
		return ScenarioDetail{}, err
	}
	if active && kExists && !bytes.Equal(old, kdata) {
		return ScenarioDetail{}, ErrActiveDrift
	}

	if active {
		st.Pending = &pendingOp{Op: "rename-active", From: name, To: newName}
		if err := writeState(p, *st); err != nil {
			return ScenarioDetail{}, err
		}
	}
	if err := os.Rename(p.scenarioPath(name), p.scenarioPath(newName)); err != nil {
		return ScenarioDetail{}, err
	}
	if active {
		st.Active = newName
		st.Pending = nil
		if err := writeState(p, *st); err != nil {
			return ScenarioDetail{}, err
		}
	}
	return s.detail(p, newName, old)
}

// Delete moves a non-active scenario to .trash/. The active scenario cannot be
// deleted. The file is never unlinked without a trash copy first.
func (s *Store) Delete(ctx context.Context, p Paths, name, ifMatch string) (trashed string, err error) {
	_ = ctx
	var rel string
	e := s.mutate(p, func(st *storeState) error {
		if !validName(name) {
			return ErrNotFound
		}
		data, err := os.ReadFile(p.scenarioPath(name))
		if err != nil {
			if os.IsNotExist(err) {
				return ErrNotFound
			}
			return err
		}
		if sha256Hex(data) != ifMatch {
			return ErrConflict
		}
		if st.Active == name {
			return ErrScenarioActive
		}
		rel, err = s.trashMove(p, "scenario", name, p.scenarioPath(name))
		return err
	})
	if e != nil {
		return "", e
	}
	return rel, nil
}

// Activate copies a scenario over kcaddy.yaml, backing up a drifted kcaddy.yaml
// first. It never contacts the daemon.
func (s *Store) Activate(ctx context.Context, p Paths, name string, ifMatchActive *string) (ActivateResult, error) {
	_ = ctx
	var res ActivateResult
	err := s.mutate(p, func(st *storeState) error {
		r, err := s.activate(p, st, name, ifMatchActive)
		if err != nil {
			return err
		}
		res = r
		return nil
	})
	if err != nil {
		return ActivateResult{}, err
	}
	return res, nil
}

func (s *Store) activate(p Paths, st *storeState, name string, ifMatchActive *string) (ActivateResult, error) {
	if !validName(name) {
		return ActivateResult{}, ErrNotFound
	}
	data, err := os.ReadFile(p.scenarioPath(name))
	if err != nil {
		if os.IsNotExist(err) {
			return ActivateResult{}, ErrNotFound
		}
		return ActivateResult{}, err
	}

	kdata, kExists, err := readConfig(p)
	if err != nil {
		return ActivateResult{}, err
	}
	if err := checkActiveToken(kdata, kExists, ifMatchActive); err != nil {
		return ActivateResult{}, err
	}

	// Document-level findings are warnings so a migrated production config can
	// always be re-activated; any remaining error blocks.
	lr := caddyconfig.Lint(data, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksWarn})
	if lr.HasErrors() {
		return ActivateResult{}, &ValidationError{Issues: lr.Issues}
	}

	var backup string
	if kExists && st.Active != "" {
		if cur, err := os.ReadFile(p.scenarioPath(st.Active)); err == nil && !bytes.Equal(kdata, cur) {
			backup, err = s.trashWrite(p, "kcaddy", "kcaddy", kdata)
			if err != nil {
				return ActivateResult{}, err
			}
		}
	}

	st.Pending = &pendingOp{Op: "activate", From: st.Active, To: name}
	if err := writeState(p, *st); err != nil {
		return ActivateResult{}, err
	}
	if err := s.writeKcaddy(p, data); err != nil {
		return ActivateResult{}, err
	}
	st.Active = name
	st.Pending = nil
	if err := writeState(p, *st); err != nil {
		return ActivateResult{}, err
	}

	return ActivateResult{
		Active: name, SHA256: sha256Hex(data), Bytes: int64(len(data)),
		Backup: backup, Issues: lr.Issues,
	}, nil
}

// Adopt copies the out-of-band kcaddy.yaml into the active scenario, backing up
// the scenario's previous bytes first. If already in sync it writes nothing.
func (s *Store) Adopt(ctx context.Context, p Paths, ifMatchActive string) (SaveResult, error) {
	_ = ctx
	var res SaveResult
	err := s.mutate(p, func(st *storeState) error {
		r, err := s.adopt(p, st, ifMatchActive)
		if err != nil {
			return err
		}
		res = r
		return nil
	})
	if err != nil {
		return SaveResult{}, err
	}
	return res, nil
}

func (s *Store) adopt(p Paths, st *storeState, ifMatchActive string) (SaveResult, error) {
	kdata, kExists, err := readConfig(p)
	if err != nil {
		return SaveResult{}, err
	}
	if !kExists || sha256Hex(kdata) != ifMatchActive {
		return SaveResult{}, ErrConflict
	}
	if st.Active == "" {
		return SaveResult{}, ErrNotFound
	}

	lr := caddyconfig.Lint(kdata, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksWarn})
	if lr.HasErrors() {
		return SaveResult{}, &ValidationError{Issues: lr.Issues}
	}

	active := st.Active
	cur, err := os.ReadFile(p.scenarioPath(active))
	if err != nil {
		return SaveResult{}, err
	}
	if bytes.Equal(cur, kdata) {
		d, err := s.detail(p, active, cur)
		if err != nil {
			return SaveResult{}, err
		}
		return SaveResult{Detail: d}, nil
	}

	backup, err := s.trashWrite(p, "scenario", active, cur)
	if err != nil {
		return SaveResult{}, err
	}
	st.Pending = &pendingOp{Op: "adopt", To: active}
	if err := writeState(p, *st); err != nil {
		return SaveResult{}, err
	}
	if err := atomicfile.Write(p.scenarioPath(active), kdata, 0o600); err != nil {
		return SaveResult{}, err
	}
	st.Pending = nil
	if err := writeState(p, *st); err != nil {
		return SaveResult{}, err
	}

	d, err := s.detail(p, active, kdata)
	if err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Detail: d, Backup: backup}, nil
}

// checkActiveToken validates ifMatchActive against kcaddy.yaml. When the file
// exists the token must be non-nil and equal to its sha; when it does not exist
// the token must be nil (or empty). Anything else is ErrConflict.
func checkActiveToken(kdata []byte, kExists bool, ifMatchActive *string) error {
	if kExists {
		if ifMatchActive == nil || *ifMatchActive != sha256Hex(kdata) {
			return ErrConflict
		}
		return nil
	}
	if ifMatchActive != nil && strings.TrimSpace(*ifMatchActive) != "" {
		return ErrConflict
	}
	return nil
}

// droppedObjects returns the named objects present in oldData but absent from the
// new content (whose node tree is newRoot).
func droppedObjects(oldData []byte, p Paths, newRoot *yaml.Node) []ObjectRef {
	oldLR := p.lintContent(oldData)
	oldSet := namedObjects(oldLR.Root)
	newSet := namedObjects(newRoot)
	var removed []ObjectRef
	for ref := range oldSet {
		if _, ok := newSet[ref]; !ok {
			removed = append(removed, ref)
		}
	}
	return removed
}

// namedObjects collects the named objects of a scenario node tree: helper map
// entries (headers, filters, matchers, reverse_proxy) by key and sites by
// sitename.
func namedObjects(root *yaml.Node) map[ObjectRef]struct{} {
	out := map[ObjectRef]struct{}{}
	top := topMapping(root)
	if top == nil {
		return out
	}
	helperSections := map[string]string{
		"headers": "headers", "filters": "filters",
		"matchers": "matchers", "reverse_proxy": "reverse_proxy",
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		k := top.Content[i].Value
		v := top.Content[i+1]
		switch {
		case k == "helpers" && v.Kind == yaml.MappingNode:
			for j := 0; j+1 < len(v.Content); j += 2 {
				sec, ok := helperSections[v.Content[j].Value]
				names := v.Content[j+1]
				if !ok || names.Kind != yaml.MappingNode {
					continue
				}
				for m := 0; m+1 < len(names.Content); m += 2 {
					out[ObjectRef{Section: sec, Name: names.Content[m].Value}] = struct{}{}
				}
			}
		case k == "sites" && v.Kind == yaml.SequenceNode:
			for _, site := range v.Content {
				if name := mappingValue(site, "sitename"); name != "" {
					out[ObjectRef{Section: "sites", Name: name}] = struct{}{}
				}
			}
		}
	}
	return out
}

// mappingValue returns the scalar value for key in a mapping node, or "".
func mappingValue(node *yaml.Node, key string) string {
	if node == nil || node.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1].Value
		}
	}
	return ""
}

// recoverSaveActive re-copies scenarios/<to>.yaml over kcaddy.yaml when they differ.
func recoverSaveActive(p Paths, st *storeState) error {
	data, err := os.ReadFile(p.scenarioPath(st.Pending.To))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	kdata, _, err := readConfig(p)
	if err != nil {
		return err
	}
	if bytes.Equal(data, kdata) {
		return nil
	}
	return atomicfile.Write(p.ConfigPath, data, 0o600)
}

// recoverActivate finishes an interrupted activate: copy scenarios/<to>.yaml over
// kcaddy.yaml and set active to <to> when the file exists, else fall back to <from>.
func recoverActivate(p Paths, st *storeState) error {
	to, from := st.Pending.To, st.Pending.From
	if fileExists(p.scenarioPath(to)) {
		data, err := os.ReadFile(p.scenarioPath(to))
		if err != nil {
			return err
		}
		if err := atomicfile.Write(p.ConfigPath, data, 0o600); err != nil {
			return err
		}
		st.Active = to
		return nil
	}
	st.Active = from
	return nil
}

// recoverAdopt finishes an interrupted adopt: copy kcaddy.yaml over scenarios/<to>.yaml.
func recoverAdopt(p Paths, st *storeState) error {
	kdata, kExists, err := readConfig(p)
	if err != nil {
		return err
	}
	if !kExists {
		return nil
	}
	return atomicfile.Write(p.scenarioPath(st.Pending.To), kdata, 0o600)
}

// recoverRenameActive sets active to whichever of the two files exists (to wins).
func recoverRenameActive(p Paths, st *storeState) error {
	switch {
	case fileExists(p.scenarioPath(st.Pending.To)):
		st.Active = st.Pending.To
	case fileExists(p.scenarioPath(st.Pending.From)):
		st.Active = st.Pending.From
	}
	return nil
}
