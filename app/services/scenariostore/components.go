package scenariostore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/yamledit"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// Component write-side errors mapped by the HTTP layer to stable store codes.
var (
	ErrInvalidSection  = errors.New("scenariostore: invalid section")
	ErrComponentExists = errors.New("scenariostore: component already exists")
	ErrAmbiguous       = errors.New("scenariostore: component id is ambiguous")
)

// maxComponentName and maxNoteLen cap a component name and its note, in runes.
const (
	maxComponentName = 64
	maxNoteLen       = 512
)

// ReferencedError reports that a delete was refused because the object is still
// referenced. References lists the blocking references (field, at_name and
// raw_text; glob references do not block). It maps to 409 component_referenced.
type ReferencedError struct{ References []Reference }

func (e *ReferencedError) Error() string { return "scenariostore: component is referenced" }

// Reference is a resolved reference for the API: the referencing object
// (Section, Name, ID derived from the caddyconfig.Ref FromPath), the full path
// of the referencing field, and the kind and rewritable flag of the reference.
// The store resolves caddyconfig.Ref to this shape because the referencing
// object's name (a sitename) and id need the parsed node tree, which only the
// store holds when a ReferencedError is raised before any write.
type Reference struct {
	Section    string
	Name       string
	ID         uuid.UUID
	Field      string
	Kind       string
	Rewritable bool
}

// ComponentRow is one row of a component list.
type ComponentRow struct {
	ID                uuid.UUID
	Section           string
	Name              string
	Note              string
	Values            any
	IssueCount        int
	ReferencedByCount int
}

// ComponentDetail is one component with its YAML, issues and inbound references.
type ComponentDetail struct {
	ComponentRow
	YAML         string
	Issues       []caddyconfig.Issue
	ReferencedBy []Reference
}

// ComponentPage is one page of a component list.
type ComponentPage struct {
	Data       []ComponentRow
	NextCursor *string
}

// ComponentInput is the body of a component create or update. For create Name is
// the new name; for update an empty Name keeps the current name and a different
// Name renames the object.
type ComponentInput struct {
	Name          string
	Note          *string
	Values        any
	CopyOf        *uuid.UUID
	IfMatchSHA256 string
}

// ComponentResult is the result of a component create or update: the new detail,
// the scenario's new sha, the rename cascade counts and any warnings.
type ComponentResult struct {
	Component       ComponentDetail
	ScenarioSHA256  string
	RenamedRefs     int
	UnrewrittenRefs []Reference
	Warnings        []caddyconfig.Issue
	ScenarioActive  bool
}

// --- reads ---

// ListComponents returns one page of a scenario's components. An empty section
// lists every section, in catalogue order then by name; a non-empty section is
// checked against the catalogue (ErrInvalidSection). Reads work on a virtual
// scenario and create nothing.
func (s *Store) ListComponents(ctx context.Context, p Paths, scenario, section, cursor string, limit int) (ComponentPage, error) {
	_ = ctx
	unlock := atomicfile.RLock(atomicfile.Key(p.ConfigPath))
	defer unlock()

	if section != "" {
		if _, ok := caddyconfig.SectionByID(section); !ok {
			return ComponentPage{}, ErrInvalidSection
		}
	}
	data, err := s.readScenarioBytes(p, scenario)
	if err != nil {
		return ComponentPage{}, err
	}
	root, perr := yamledit.Parse(data)
	lr := p.lintContent(data)
	var refs []caddyconfig.Ref
	if perr == nil {
		refs = caddyconfig.References(lr.Doc, root)
	}

	sections := caddyconfig.SectionIDs()
	if section != "" {
		sections = []string{section}
	}
	type keyed struct {
		row ComponentRow
		key string
	}
	var rows []keyed
	for i, secID := range sections {
		order := i
		if section != "" {
			order = sectionOrder(secID)
		}
		if perr == nil {
			for _, row := range s.sectionRows(root, lr, refs, secID) {
				rows = append(rows, keyed{row: row, key: fmt.Sprintf("%03d:%s", order, row.Name)})
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].key < rows[j].key })

	limit = clampLimit(limit)
	start := 0
	if cursor != "" {
		after := decodeCursor(cursor)
		start = sort.Search(len(rows), func(i int) bool { return rows[i].key > after })
	}
	end := len(rows)
	var next *string
	if start+limit < len(rows) {
		end = start + limit
		c := encodeCursor(rows[end-1].key)
		next = &c
	}

	page := ComponentPage{Data: []ComponentRow{}, NextCursor: next}
	for _, k := range rows[start:end] {
		page.Data = append(page.Data, k.row)
	}
	return page, nil
}

// GetComponent returns one component's detail. section is checked against the
// catalogue before the id is resolved; a syntactically valid but unknown id is
// ErrNotFound and a duplicated sitename is ErrAmbiguous.
func (s *Store) GetComponent(ctx context.Context, p Paths, scenario, section string, id uuid.UUID) (ComponentDetail, error) {
	_ = ctx
	unlock := atomicfile.RLock(atomicfile.Key(p.ConfigPath))
	defer unlock()

	if _, ok := caddyconfig.SectionByID(section); !ok {
		return ComponentDetail{}, ErrInvalidSection
	}
	data, err := s.readScenarioBytes(p, scenario)
	if err != nil {
		return ComponentDetail{}, err
	}
	root, perr := yamledit.Parse(data)
	if perr != nil {
		return ComponentDetail{}, ErrNotFound
	}
	name, index, err := resolveComponent(root, section, id)
	if err != nil {
		return ComponentDetail{}, err
	}
	lr := p.lintContent(data)
	refs := caddyconfig.References(lr.Doc, root)
	return s.buildDetail(root, lr, refs, section, name, index), nil
}

// ValidateComponent applies the same edit as a write to an in-memory copy and
// returns the lint issues and the object's path. It writes nothing and needs no
// token.
func (s *Store) ValidateComponent(ctx context.Context, p Paths, scenario, section, name string, values any) ([]caddyconfig.Issue, string, error) {
	_ = ctx
	unlock := atomicfile.RLock(atomicfile.Key(p.ConfigPath))
	defer unlock()

	sec, ok := caddyconfig.SectionByID(section)
	if !ok {
		return nil, "", ErrInvalidSection
	}
	data, err := s.readScenarioBytes(p, scenario)
	if err != nil {
		return nil, "", err
	}
	root, perr := yamledit.Parse(data)
	if perr != nil {
		return nil, "", ErrNotFound
	}
	effName := "default"
	if sec.Kind != caddyconfig.KindSingleton {
		effName = SanitizeName(name)
	}
	vals, _ := SanitizeValues(sec, values)
	loc := yamledit.Locator{Section: section, Name: effName}
	if _, found := yamledit.Find(root, loc); found {
		if _, err := yamledit.Patch(root, loc, vals, nil); err != nil {
			return nil, "", err
		}
	} else {
		vn, err := yamledit.FromValue(vals)
		if err != nil {
			return nil, "", err
		}
		if err := yamledit.Insert(root, loc, vn, ""); err != nil {
			return nil, "", err
		}
	}
	op := objectPath(sec, root, effName, -1)
	next, err := yamledit.Emit(root)
	if err != nil {
		return nil, "", err
	}
	lr := caddyconfig.Lint(next, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
	return lr.Issues, op, nil
}

// --- writes ---

// CreateComponent adds a new object to a section. The value comes from Values or
// from a deep copy of the CopyOf component. Every write goes through Update.
func (s *Store) CreateComponent(ctx context.Context, p Paths, scenario, section string, in ComponentInput) (ComponentResult, error) {
	sec, ok := caddyconfig.SectionByID(section)
	if !ok {
		return ComponentResult{}, ErrInvalidSection
	}
	var (
		finalName string
		objPath   string
	)
	detail, err := s.Update(ctx, p, scenario, in.IfMatchSHA256, func(old []byte) ([]byte, error) {
		root, err := yamledit.Parse(old)
		if err != nil {
			return nil, err
		}
		name, err := sanitiseComponentName(sec, in.Name)
		if err != nil {
			return nil, err
		}
		op := objectPath(sec, root, name, -1)

		var valueNode *yaml.Node
		note := ""
		if in.CopyOf != nil {
			srcName, _, err := resolveComponent(root, section, *in.CopyOf)
			if err != nil {
				return nil, err
			}
			src, ok := yamledit.Find(root, yamledit.Locator{Section: section, Name: srcName})
			if !ok {
				return nil, ErrNotFound
			}
			frag, err := yamledit.Fragment(src.Value, yamledit.Note(src))
			if err != nil {
				return nil, err
			}
			if valueNode, note, err = yamledit.ParseFragment(frag); err != nil {
				return nil, err
			}
		} else {
			vals, issues := SanitizeValues(sec, in.Values)
			if len(issues) > 0 {
				return nil, &ValidationError{Issues: prefixIssues(issues, op), ObjectPath: op}
			}
			if valueNode, err = yamledit.FromValue(vals); err != nil {
				return nil, err
			}
		}
		if in.Note != nil {
			n, err := SanitizeSingleLine(*in.Note, maxNoteLen)
			if err != nil {
				return nil, &ValidationError{Issues: []caddyconfig.Issue{tooLongIssue(op+".note", n, maxNoteLen)}, ObjectPath: op}
			}
			note = n
		}
		if err := yamledit.Insert(root, yamledit.Locator{Section: section, Name: name}, valueNode, note); err != nil {
			if errors.Is(err, yamledit.ErrExists) {
				return nil, ErrComponentExists
			}
			return nil, err
		}
		finalName = name
		objPath = objectPath(sec, root, name, -1)
		return yamledit.Emit(root)
	})
	if err != nil {
		setObjectPath(err, objPath)
		return ComponentResult{}, err
	}
	return s.componentResult(p, detail, section, finalName, 0, nil, nil)
}

// UpdateComponent edits one object. A different Name renames it and rewrites the
// references that point at it; style changes on emit become style_changed
// warnings.
func (s *Store) UpdateComponent(ctx context.Context, p Paths, scenario, section string, id uuid.UUID, in ComponentInput) (ComponentResult, error) {
	sec, ok := caddyconfig.SectionByID(section)
	if !ok {
		return ComponentResult{}, ErrInvalidSection
	}
	var (
		finalName   string
		objPath     string
		renamed     int
		unrewritten []caddyconfig.Ref
		warnings    []caddyconfig.Issue
	)
	detail, err := s.Update(ctx, p, scenario, in.IfMatchSHA256, func(old []byte) ([]byte, error) {
		root, err := yamledit.Parse(old)
		if err != nil {
			return nil, err
		}
		oldName, index, err := resolveComponent(root, section, id)
		if err != nil {
			return nil, err
		}
		newName := oldName
		if in.Name != "" {
			if newName, err = sanitiseComponentName(sec, in.Name); err != nil {
				return nil, err
			}
		}
		if newName != oldName {
			lr := p.lintContent(old)
			refs := caddyconfig.References(lr.Doc, root)
			rr, err := yamledit.Rename(root, yamledit.Locator{Section: section, Name: oldName}, newName, refs)
			if err != nil {
				if errors.Is(err, yamledit.ErrExists) {
					return nil, ErrComponentExists
				}
				return nil, err
			}
			renamed = rr.Rewritten
			unrewritten = rr.Unrewritten
		}
		op := objectPath(sec, root, newName, index)

		vals, issues := SanitizeValues(sec, in.Values)
		if len(issues) > 0 {
			return nil, &ValidationError{Issues: prefixIssues(issues, op), ObjectPath: op}
		}
		var notePtr *string
		if in.Note != nil {
			n, err := SanitizeSingleLine(*in.Note, maxNoteLen)
			if err != nil {
				return nil, &ValidationError{Issues: []caddyconfig.Issue{tooLongIssue(op+".note", n, maxNoteLen)}, ObjectPath: op}
			}
			notePtr = &n
		}
		pr, err := yamledit.Patch(root, yamledit.Locator{Section: section, Name: newName}, vals, notePtr)
		if err != nil {
			return nil, err
		}
		for _, path := range pr.StyleChanged {
			warnings = append(warnings, caddyconfig.Issue{
				Path: path, Code: "style_changed", Severity: caddyconfig.SeverityWarning,
				Message: "scalar style changed when the object was re-emitted",
			})
		}
		finalName = newName
		objPath = objectPath(sec, root, newName, index)
		return yamledit.Emit(root)
	})
	if err != nil {
		setObjectPath(err, objPath)
		return ComponentResult{}, err
	}
	return s.componentResult(p, detail, section, finalName, renamed, unrewritten, warnings)
}

// DeleteComponent removes an object to the trash. field, at_name and raw_text
// references that target it block the delete with *ReferencedError; glob
// references do not. The removed fragment and its note are written to trash
// before the scenario is written.
func (s *Store) DeleteComponent(ctx context.Context, p Paths, scenario, section string, id uuid.UUID, ifMatch string) (trashed, scenarioSHA string, err error) {
	if _, ok := caddyconfig.SectionByID(section); !ok {
		return "", "", ErrInvalidSection
	}
	var trashedRel string
	detail, err := s.Update(ctx, p, scenario, ifMatch, func(old []byte) ([]byte, error) {
		root, err := yamledit.Parse(old)
		if err != nil {
			return nil, err
		}
		name, _, err := resolveComponent(root, section, id)
		if err != nil {
			return nil, err
		}
		lr := p.lintContent(old)
		refs := caddyconfig.References(lr.Doc, root)
		var blocking []caddyconfig.Ref
		for _, ref := range refs {
			if ref.TargetSection != section || ref.TargetName != name {
				continue
			}
			switch ref.Kind {
			case caddyconfig.RefField, caddyconfig.RefAtName, caddyconfig.RefRawText:
				blocking = append(blocking, ref)
			}
		}
		if len(blocking) > 0 {
			return nil, &ReferencedError{References: resolveReferences(root, blocking)}
		}
		val, note, err := yamledit.Remove(root, yamledit.Locator{Section: section, Name: name})
		if err != nil {
			return nil, err
		}
		frag, err := yamledit.Fragment(val, note)
		if err != nil {
			return nil, err
		}
		if trashedRel, err = s.trashWrite(p, "component", scenario+"-"+section+"-"+name, frag); err != nil {
			return nil, err
		}
		return yamledit.Emit(root)
	})
	if err != nil {
		return "", "", err
	}
	return trashedRel, detail.SHA256, nil
}

// --- helpers ---

// readScenarioBytes returns the stored bytes of a scenario (real or virtual),
// without creating anything. The caller holds the read lock.
func (s *Store) readScenarioBytes(p Paths, scenario string) ([]byte, error) {
	if !validName(scenario) {
		return nil, ErrNotFound
	}
	r, err := resolve(p)
	if err != nil {
		return nil, err
	}
	if data, err := os.ReadFile(p.scenarioPath(scenario)); err == nil {
		return data, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if r.kExists && scenario == r.virtualName {
		return r.kdata, nil
	}
	return nil, ErrNotFound
}

// componentResult builds a ComponentResult from the scenario written by Update.
func (s *Store) componentResult(p Paths, detail ScenarioDetail, section, name string, renamed int, unrewritten []caddyconfig.Ref, warnings []caddyconfig.Issue) (ComponentResult, error) {
	data := []byte(detail.Content)
	root, err := yamledit.Parse(data)
	if err != nil {
		return ComponentResult{}, err
	}
	lr := p.lintContent(data)
	refs := caddyconfig.References(lr.Doc, root)
	_, index, _ := resolveComponent(root, section, ComponentID(section, name))
	cd := s.buildDetail(root, lr, refs, section, name, index)
	return ComponentResult{
		Component:       cd,
		ScenarioSHA256:  detail.SHA256,
		RenamedRefs:     renamed,
		UnrewrittenRefs: resolveReferences(root, unrewritten),
		Warnings:        warnings,
		ScenarioActive:  detail.Active,
	}, nil
}

// buildDetail builds one component's detail from the parsed tree, the lint
// result and the document's references.
func (s *Store) buildDetail(root *yaml.Node, lr caddyconfig.LintResult, refs []caddyconfig.Ref, section, name string, index int) ComponentDetail {
	sec, _ := caddyconfig.SectionByID(section)
	e, _ := yamledit.Find(root, yamledit.Locator{Section: section, Name: name})
	note := yamledit.Note(e)
	op := objectPath(sec, root, name, index)
	yamlBytes, _ := yamledit.Fragment(e.Value, note)

	var issues []caddyconfig.Issue
	for _, iss := range lr.Issues {
		if pathUnder(iss.Path, op) {
			issues = append(issues, iss)
		}
	}
	var refBy []Reference
	for _, ref := range refs {
		if ref.TargetSection == section && ref.TargetName == name {
			refBy = append(refBy, resolveReference(root, ref))
		}
	}
	return ComponentDetail{
		ComponentRow: ComponentRow{
			ID: ComponentID(section, name), Section: section, Name: name, Note: note,
			Values: componentValues(sec, e), IssueCount: len(issues), ReferencedByCount: len(refBy),
		},
		YAML:         string(yamlBytes),
		Issues:       issues,
		ReferencedBy: refBy,
	}
}

// sectionRows returns the component rows of one section.
func (s *Store) sectionRows(root *yaml.Node, lr caddyconfig.LintResult, refs []caddyconfig.Ref, secID string) []ComponentRow {
	sec, ok := caddyconfig.SectionByID(secID)
	if !ok {
		return nil
	}
	entries, err := yamledit.List(root, secID)
	if err != nil {
		return nil
	}
	var out []ComponentRow
	for _, e := range entries {
		vals := componentValues(sec, e)
		if secID == "document" && isEmptyMap(vals) {
			continue // the document pseudo-object is listed only when a field is set
		}
		op := objectPath(sec, root, e.Name, e.Index)
		id := ComponentID(secID, e.Name)
		issueCount := 0
		for _, iss := range lr.Issues {
			if pathUnder(iss.Path, op) {
				issueCount++
			}
		}
		refCount := 0
		for _, ref := range refs {
			if ref.TargetSection == secID && ref.TargetName == e.Name {
				refCount++
			}
		}
		out = append(out, ComponentRow{
			ID: id, Section: secID, Name: e.Name, Note: yamledit.Note(e),
			Values: vals, IssueCount: issueCount, ReferencedByCount: refCount,
		})
	}
	return out
}

// resolveComponent lists the section and returns the name and sites index the id
// addresses. No match is ErrNotFound; more than one (duplicate sitename) is
// ErrAmbiguous.
func resolveComponent(root *yaml.Node, section string, id uuid.UUID) (name string, index int, err error) {
	entries, err := yamledit.List(root, section)
	if err != nil {
		if errors.Is(err, yamledit.ErrNotFound) {
			return "", -1, ErrNotFound
		}
		return "", -1, err
	}
	var matches []yamledit.Entry
	for _, e := range entries {
		if ComponentID(section, e.Name) == id {
			matches = append(matches, e)
		}
	}
	switch len(matches) {
	case 0:
		return "", -1, ErrNotFound
	case 1:
		return matches[0].Name, matches[0].Index, nil
	default:
		return "", -1, ErrAmbiguous
	}
}

// componentValues returns the JSON-able value of one object. For the document
// pseudo-object it is only the document's own fields, never the whole tree.
func componentValues(sec caddyconfig.Section, e yamledit.Entry) any {
	if sec.ID == "document" {
		m := map[string]any{}
		if e.Value != nil && e.Value.Kind == yaml.MappingNode {
			for _, f := range sec.Fields {
				for i := 0; i+1 < len(e.Value.Content); i += 2 {
					if e.Value.Content[i].Value == f.Key {
						m[f.Key] = yamledit.Value(e.Value.Content[i+1])
					}
				}
			}
		}
		return m
	}
	return yamledit.Value(e.Value)
}

// objectPath is the YAML path of one object: force_rebuild for the document, the
// section YAMLPath for a singleton, helpers.<section>.<name> for a map, and
// sites[index] for a list (index < 0 falls back to a sitename lookup).
func objectPath(sec caddyconfig.Section, root *yaml.Node, name string, index int) string {
	switch sec.Kind {
	case caddyconfig.KindSingleton:
		if sec.YAMLPath == "" {
			return "force_rebuild"
		}
		return sec.YAMLPath
	case caddyconfig.KindMap:
		return sec.YAMLPath + "." + name
	case caddyconfig.KindList:
		if index < 0 {
			index = siteIndex(root, name)
		}
		return fmt.Sprintf("%s[%d]", sec.YAMLPath, index)
	}
	return ""
}

// siteIndex returns the index of the first sites entry whose sitename equals
// name, or -1.
func siteIndex(root *yaml.Node, name string) int {
	top := topMapping(root)
	if top == nil {
		return -1
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "sites" && top.Content[i+1].Kind == yaml.SequenceNode {
			for idx, item := range top.Content[i+1].Content {
				if mappingValue(item, "sitename") == name {
					return idx
				}
			}
		}
	}
	return -1
}

// resolveReferences resolves a list of caddyconfig.Ref against the tree.
func resolveReferences(root *yaml.Node, refs []caddyconfig.Ref) []Reference {
	if len(refs) == 0 {
		return nil
	}
	out := make([]Reference, 0, len(refs))
	for _, ref := range refs {
		out = append(out, resolveReference(root, ref))
	}
	return out
}

// resolveReference resolves one caddyconfig.Ref: the referencing object's
// section, name and id from its FromPath, and the full field path.
func resolveReference(root *yaml.Node, ref caddyconfig.Ref) Reference {
	section, name := referencingObject(root, ref.FromPath)
	field := ref.FromPath
	if ref.Field != "" {
		field = ref.FromPath + "." + ref.Field
	}
	return Reference{
		Section: section, Name: name, ID: ComponentID(section, name),
		Field: field, Kind: ref.Kind, Rewritable: ref.Rewritable,
	}
}

// topKeyToSection maps a top-level key to its singleton section id.
var topKeyToSection = map[string]string{
	"paths": "paths", "coraza": "coraza", "fingerprints": "fingerprints",
	"honeypot": "honeypot", "Caddyfile": "caddyfile", "force_rebuild": "document",
}

// referencingObject returns the section and name of the object a reference
// FromPath names. helpers.<section>.<name> and sites[index] resolve directly;
// a sites index resolves to its sitename; a top-level key resolves to its
// singleton section with name "default".
func referencingObject(root *yaml.Node, fromPath string) (section, name string) {
	switch {
	case strings.HasPrefix(fromPath, "helpers."):
		rest := strings.TrimPrefix(fromPath, "helpers.")
		parts := strings.SplitN(rest, ".", 3)
		if len(parts) >= 2 {
			return parts[0], parts[1]
		}
		return parts[0], ""
	case strings.HasPrefix(fromPath, "sites["):
		if end := strings.IndexByte(fromPath, ']'); end > len("sites[") {
			if idx, err := strconv.Atoi(fromPath[len("sites["):end]); err == nil {
				return "sites", siteNameAt(root, idx)
			}
		}
		return "sites", ""
	default:
		top := fromPath
		if i := strings.IndexAny(fromPath, ".["); i >= 0 {
			top = fromPath[:i]
		}
		if sec, ok := topKeyToSection[top]; ok {
			return sec, "default"
		}
		return top, "default"
	}
}

// siteNameAt returns the sitename of the sites entry at idx, or "".
func siteNameAt(root *yaml.Node, idx int) string {
	top := topMapping(root)
	if top == nil {
		return ""
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "sites" && top.Content[i+1].Kind == yaml.SequenceNode {
			seq := top.Content[i+1]
			if idx >= 0 && idx < len(seq.Content) {
				return mappingValue(seq.Content[idx], "sitename")
			}
		}
	}
	return ""
}

// sanitiseComponentName sanitises a component name: a singleton is always
// "default"; otherwise SanitizeName, the section's NamePattern (when set) and a
// 64-rune cap apply. An empty name is ErrInvalidName; a name over length or off
// the pattern is a *ValidationError.
func sanitiseComponentName(sec caddyconfig.Section, raw string) (string, error) {
	if sec.Kind == caddyconfig.KindSingleton {
		return "default", nil
	}
	name := SanitizeName(raw)
	if name == "" {
		return "", ErrInvalidName
	}
	op := sec.YAMLPath + "." + name
	if utf8.RuneCountInString(name) > maxComponentName {
		return "", &ValidationError{Issues: []caddyconfig.Issue{tooLongIssue(op, name, maxComponentName)}, ObjectPath: sec.YAMLPath + "." + name}
	}
	if sec.NamePattern != "" {
		re, err := regexp.Compile(sec.NamePattern)
		if err == nil && !re.MatchString(name) {
			return "", &ValidationError{
				Issues: []caddyconfig.Issue{{
					Path: op, Code: "profile.name", Severity: caddyconfig.SeverityError,
					Message: "name does not match " + sec.NamePattern, Received: name, ReceivedKind: "string",
				}},
				ObjectPath: op,
			}
		}
	}
	return name, nil
}

// prefixIssues prefixes each issue path with the object path, so a sanitiser
// issue reported relative to the object is placed under it.
func prefixIssues(issues []caddyconfig.Issue, op string) []caddyconfig.Issue {
	out := make([]caddyconfig.Issue, len(issues))
	for i, iss := range issues {
		if iss.Path != "" && op != "" {
			iss.Path = op + "." + iss.Path
		}
		out[i] = iss
	}
	return out
}

// setObjectPath sets op on a *ValidationError that does not already carry one.
func setObjectPath(err error, op string) {
	var ve *ValidationError
	if errors.As(err, &ve) && ve.ObjectPath == "" {
		ve.ObjectPath = op
	}
}

// pathUnder reports whether issue path p lies at or under base.
func pathUnder(p, base string) bool {
	return p == base || strings.HasPrefix(p, base+".") || strings.HasPrefix(p, base+"[")
}

// sectionOrder is the catalogue position of a section id, or a large value.
func sectionOrder(id string) int {
	for i, s := range caddyconfig.SectionIDs() {
		if s == id {
			return i
		}
	}
	return 1_000
}

// isEmptyMap reports whether v is an empty map[string]any.
func isEmptyMap(v any) bool {
	m, ok := v.(map[string]any)
	return ok && len(m) == 0
}
