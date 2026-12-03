package scenariostore

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/yamledit"
	"github.com/google/uuid"
)

// Disable turns a scenario component into a template (component -> file); enable
// turns a template into a scenario component (file -> scenario). Both touch two
// files and record a pending op so an interrupted move is finished or rolled
// back by the next mutation. A consumed or rolled-back template is moved to
// .trash/, never unlinked (soft delete).

func init() {
	recoverRegistry["disable"] = recoverDisable
	recoverRegistry["enable"] = recoverEnable
}

// DisableResult is the result of DisableComponent: the new template and the
// scenario's new sha.
type DisableResult struct {
	Template       TemplateRow
	ScenarioSHA256 string
}

// EnableResult is the result of EnableTemplate: the inserted component, the
// scenario's new sha, and the trash path of the consumed template.
type EnableResult struct {
	Component      ComponentDetail
	ScenarioSHA256 string
	Trashed        string
}

// DisableComponent moves a scenario component into a template. References of kind
// field, at_name or raw_text block with *ReferencedError; after removal the
// remaining document must lint clean. The template name is templateName when
// given, else the component name, and must match the template name grammar.
func (s *Store) DisableComponent(ctx context.Context, p Paths, scenario, section string, id uuid.UUID, ifMatch string, templateName *string) (DisableResult, error) {
	_ = ctx
	sec, err := templatableSection(section)
	if err != nil {
		return DisableResult{}, err
	}
	var res DisableResult
	err = s.mutate(p, func(st *storeState) error {
		r, err := s.disable(p, st, sec, scenario, id, ifMatch, templateName)
		if err != nil {
			return err
		}
		res = r
		return nil
	})
	if err != nil {
		return DisableResult{}, err
	}
	return res, nil
}

func (s *Store) disable(p Paths, st *storeState, sec caddyconfig.Section, scenario string, id uuid.UUID, ifMatch string, templateName *string) (DisableResult, error) {
	if !validName(scenario) {
		return DisableResult{}, ErrNotFound
	}
	old, err := os.ReadFile(p.scenarioPath(scenario))
	if err != nil {
		if os.IsNotExist(err) {
			return DisableResult{}, ErrNotFound
		}
		return DisableResult{}, err
	}
	if sha256Hex(old) != ifMatch {
		return DisableResult{}, ErrConflict
	}
	active := st.Active == scenario
	kdata, kExists, err := readConfig(p)
	if err != nil {
		return DisableResult{}, err
	}
	if active && kExists && !bytes.Equal(old, kdata) {
		return DisableResult{}, ErrActiveDrift
	}

	root, err := yamledit.Parse(old)
	if err != nil {
		return DisableResult{}, err
	}
	name, _, err := resolveComponent(root, sec.ID, id)
	if err != nil {
		return DisableResult{}, err
	}

	lr := p.lintContent(old)
	refs := caddyconfig.References(lr.Doc, root)
	var blocking []caddyconfig.Ref
	for _, ref := range refs {
		if ref.TargetSection != sec.ID || ref.TargetName != name {
			continue
		}
		switch ref.Kind {
		case caddyconfig.RefField, caddyconfig.RefAtName, caddyconfig.RefRawText:
			blocking = append(blocking, ref)
		}
	}
	if len(blocking) > 0 {
		return DisableResult{}, &ReferencedError{References: resolveReferences(root, blocking)}
	}

	tname := name
	if templateName != nil {
		tname = SanitizeName(*templateName)
	}
	if !ValidTemplateName(tname) {
		return DisableResult{}, &ValidationError{Issues: []caddyconfig.Issue{{
			Path: sec.ID + "." + name, Code: "template.name_unsafe", Severity: caddyconfig.SeverityError,
			Message: "object name is not a valid template name; supply template_name", Received: tname, ReceivedKind: "string",
		}}}
	}
	if fileExists(p.templatePath(sec.ID, tname)) {
		return DisableResult{}, ErrTemplateExists
	}

	val, note, err := yamledit.Remove(root, yamledit.Locator{Section: sec.ID, Name: name})
	if err != nil {
		return DisableResult{}, err
	}
	next, err := yamledit.Emit(root)
	if err != nil {
		return DisableResult{}, err
	}
	lr2 := caddyconfig.Lint(next, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
	if lr2.HasErrors() {
		return DisableResult{}, &ValidationError{Issues: lr2.Issues}
	}

	if sec.Kind == caddyconfig.KindList {
		setFragmentSitename(val, sec.KeyField, tname)
	}
	frag, err := yamledit.Fragment(val, note)
	if err != nil {
		return DisableResult{}, err
	}

	st.Pending = &pendingOp{Op: "disable", From: scenario + "/" + sec.ID + "/" + name, To: tname}
	if err := writeState(p, *st); err != nil {
		return DisableResult{}, err
	}
	if err := os.MkdirAll(p.sectionTemplatesDir(sec.ID), 0o700); err != nil {
		return DisableResult{}, err
	}
	if err := atomicfile.WriteExclusive(p.templatePath(sec.ID, tname), frag, 0o600); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return DisableResult{}, ErrTemplateExists
		}
		return DisableResult{}, err
	}
	if err := atomicfile.Write(p.scenarioPath(scenario), next, 0o600); err != nil {
		return DisableResult{}, err
	}
	if active {
		if err := s.writeKcaddy(p, next); err != nil {
			return DisableResult{}, &ActiveCopyError{ScenarioSaved: true, Err: err}
		}
	}
	st.Pending = nil
	if err := writeState(p, *st); err != nil {
		return DisableResult{}, err
	}
	return DisableResult{Template: s.templateRow(p, sec, tname, frag), ScenarioSHA256: sha256Hex(next)}, nil
}

// EnableTemplate inserts a template into a scenario as a component. The component
// name is asName when given, else the template name (singletons become default).
// The whole scenario must lint clean (dangling references are errors here). On
// success the template file is moved to trash.
func (s *Store) EnableTemplate(ctx context.Context, p Paths, section, name, scenario, ifMatch string, asName *string) (EnableResult, error) {
	_ = ctx
	sec, err := templatableSection(section)
	if err != nil {
		return EnableResult{}, err
	}
	var res EnableResult
	err = s.mutate(p, func(st *storeState) error {
		r, err := s.enable(p, st, sec, name, scenario, ifMatch, asName)
		if err != nil {
			return err
		}
		res = r
		return nil
	})
	if err != nil {
		return EnableResult{}, err
	}
	return res, nil
}

func (s *Store) enable(p Paths, st *storeState, sec caddyconfig.Section, name, scenario, ifMatch string, asName *string) (EnableResult, error) {
	if !ValidTemplateName(name) {
		return EnableResult{}, ErrNotFound
	}
	tpath := p.templatePath(sec.ID, name)
	tdata, err := os.ReadFile(tpath)
	if err != nil {
		if os.IsNotExist(err) {
			return EnableResult{}, ErrNotFound
		}
		return EnableResult{}, err
	}
	if !validName(scenario) {
		return EnableResult{}, ErrNotFound
	}
	old, err := os.ReadFile(p.scenarioPath(scenario))
	if err != nil {
		if os.IsNotExist(err) {
			return EnableResult{}, ErrNotFound
		}
		return EnableResult{}, err
	}
	if sha256Hex(old) != ifMatch {
		return EnableResult{}, ErrConflict
	}
	active := st.Active == scenario
	kdata, kExists, err := readConfig(p)
	if err != nil {
		return EnableResult{}, err
	}
	if active && kExists && !bytes.Equal(old, kdata) {
		return EnableResult{}, ErrActiveDrift
	}

	rawName := name
	if asName != nil {
		rawName = *asName
	}
	compName, err := sanitiseComponentName(sec, rawName)
	if err != nil {
		return EnableResult{}, err
	}

	root, err := yamledit.Parse(old)
	if err != nil {
		return EnableResult{}, err
	}
	if _, exists := yamledit.Find(root, yamledit.Locator{Section: sec.ID, Name: compName}); exists {
		return EnableResult{}, ErrComponentExists
	}

	valueNode, note, err := yamledit.ParseFragment(tdata)
	if err != nil {
		return EnableResult{}, err
	}
	if sec.Kind == caddyconfig.KindList {
		setFragmentSitename(valueNode, sec.KeyField, compName)
	}
	if err := yamledit.Insert(root, yamledit.Locator{Section: sec.ID, Name: compName}, valueNode, note); err != nil {
		if errors.Is(err, yamledit.ErrExists) {
			return EnableResult{}, ErrComponentExists
		}
		return EnableResult{}, err
	}
	next, err := yamledit.Emit(root)
	if err != nil {
		return EnableResult{}, err
	}
	lr := caddyconfig.Lint(next, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
	if lr.HasErrors() {
		return EnableResult{}, &ValidationError{Issues: lr.Issues}
	}

	st.Pending = &pendingOp{Op: "enable", From: sec.ID + "/" + name, To: scenario + "/" + compName}
	if err := writeState(p, *st); err != nil {
		return EnableResult{}, err
	}
	if err := atomicfile.Write(p.scenarioPath(scenario), next, 0o600); err != nil {
		return EnableResult{}, err
	}
	if active {
		if err := s.writeKcaddy(p, next); err != nil {
			return EnableResult{}, &ActiveCopyError{ScenarioSaved: true, Err: err}
		}
	}
	trashed, err := s.trashMove(p, "template", sec.ID+"-"+name, tpath)
	if err != nil {
		return EnableResult{}, err
	}
	st.Pending = nil
	if err := writeState(p, *st); err != nil {
		return EnableResult{}, err
	}

	rootNew, err := yamledit.Parse(next)
	if err != nil {
		return EnableResult{}, err
	}
	lrNew := p.lintContent(next)
	refs := caddyconfig.References(lrNew.Doc, rootNew)
	_, index, _ := resolveComponent(rootNew, sec.ID, ComponentID(sec.ID, compName))
	cd := s.buildDetail(rootNew, lrNew, refs, sec.ID, compName, index)
	return EnableResult{Component: cd, ScenarioSHA256: sha256Hex(next), Trashed: trashed}, nil
}

// --- recovery ---

// recoverDisable finishes an interrupted disable. If the scenario still holds the
// object (the scenario write never happened) and the template exists, the half-
// written template is rolled back to trash. If the object is gone, the disable
// completed and there is nothing to do.
func recoverDisable(p Paths, st *storeState) error {
	parts := strings.SplitN(st.Pending.From, "/", 3)
	if len(parts) != 3 {
		return nil
	}
	scenario, section, name := parts[0], parts[1], parts[2]
	tname := st.Pending.To
	if _, ok := caddyconfig.SectionByID(section); !ok || !validName(scenario) || !ValidTemplateName(tname) {
		return nil
	}
	present, err := scenarioHasObject(p, scenario, section, name)
	if err != nil {
		return err
	}
	tpath := p.templatePath(section, tname)
	if present && fileExists(tpath) {
		if _, err := (&Store{}).trashMove(p, "template", section+"-"+tname, tpath); err != nil {
			return err
		}
	}
	return nil
}

// recoverEnable finishes an interrupted enable. If the scenario holds the object
// (the scenario write happened) and the template still exists (the trash move
// did not), the template is moved to trash to complete the enable.
func recoverEnable(p Paths, st *storeState) error {
	from := strings.SplitN(st.Pending.From, "/", 2)
	to := strings.SplitN(st.Pending.To, "/", 2)
	if len(from) != 2 || len(to) != 2 {
		return nil
	}
	section, template := from[0], from[1]
	scenario, compName := to[0], to[1]
	if _, ok := caddyconfig.SectionByID(section); !ok || !validName(scenario) || !ValidTemplateName(template) {
		return nil
	}
	present, err := scenarioHasObject(p, scenario, section, compName)
	if err != nil {
		return err
	}
	tpath := p.templatePath(section, template)
	if present && fileExists(tpath) {
		if _, err := (&Store{}).trashMove(p, "template", section+"-"+template, tpath); err != nil {
			return err
		}
	}
	return nil
}

// scenarioHasObject reports whether the scenario file still contains the named
// object. A missing or unparsable scenario is reported as absent.
func scenarioHasObject(p Paths, scenario, section, name string) (bool, error) {
	data, err := os.ReadFile(p.scenarioPath(scenario))
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	root, err := yamledit.Parse(data)
	if err != nil {
		return false, nil
	}
	_, ok := yamledit.Find(root, yamledit.Locator{Section: section, Name: name})
	return ok, nil
}
