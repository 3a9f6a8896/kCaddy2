package scenariostore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/atomicfile"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/yamledit"
	"gopkg.in/yaml.v3"
)

// ErrTemplateExists reports that a template of that section and name already
// exists. It maps to 409 template_exists.
var ErrTemplateExists = errors.New("scenariostore: template already exists")

// templateNameRE is the template name grammar. A path is built only after this
// passes, so a template name can never contain a path separator or "..".
var templateNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// ValidTemplateName reports whether s is a legal template name. The HTTP layer
// uses it to answer 400 invalid_name on a bad {templateName} before any store
// call builds a path.
func ValidTemplateName(s string) bool { return templateNameRE.MatchString(s) }

// A template is one object fragment stored as its own file at
// templates/<section>/<name>.yaml, shared by every scenario of one engagement.
// The file holds exactly one bare value node (never a wrapped document, never
// more than one object); for sites its sitename follows the template name.

func (p Paths) sectionTemplatesDir(section string) string {
	return filepath.Join(p.templatesDir(), section)
}

// templatePath is the file of one template. Callers must have checked the
// section (templatableSection) and the name (ValidTemplateName) first, so the
// path can never leave templates/<section>/.
func (p Paths) templatePath(section, name string) string {
	return filepath.Join(p.templatesDir(), section, name+".yaml")
}

// TemplateRow is one row of a template list.
type TemplateRow struct {
	Section    string
	Name       string
	SHA256     string
	Note       string
	Mtime      time.Time
	Valid      bool
	IssueCount int
}

// TemplateDetail is one template with its values, YAML and lint issues.
type TemplateDetail struct {
	TemplateRow
	Values any
	YAML   string
	Issues []caddyconfig.Issue
}

// TemplatePage is one page of a template list.
type TemplatePage struct {
	Data       []TemplateRow
	NextCursor *string
}

// TemplateInput is the body of a template create or update. For create Name is
// the new name; for update an empty Name keeps the current name and a different
// Name renames the file. CopyOf names an existing template of the same section.
type TemplateInput struct {
	Name          string
	Note          *string
	Values        any
	CopyOf        *string
	IfMatchSHA256 string
}

// templatableSection returns the catalogue section when it is templatable. An
// unknown or non-templatable section (document) is ErrInvalidSection, checked
// before any path is built.
func templatableSection(section string) (caddyconfig.Section, error) {
	sec, ok := caddyconfig.SectionByID(section)
	if !ok || !sec.Templatable {
		return caddyconfig.Section{}, ErrInvalidSection
	}
	return sec, nil
}

// templatableSectionIDs returns the ids of every templatable section, in
// catalogue order.
func templatableSectionIDs() []string {
	var out []string
	for _, s := range caddyconfig.Catalog() {
		if s.Templatable {
			out = append(out, s.ID)
		}
	}
	return out
}

// --- reads (no write; a missing templates/ directory is an empty list) ---

// ListTemplates returns one page of an engagement's templates. An empty section
// lists every templatable section, in catalogue order then by name; a non-empty
// section is checked (ErrInvalidSection). Entries that are not regular *.yaml
// files with a valid name are ignored.
func (s *Store) ListTemplates(ctx context.Context, p Paths, section, cursor string, limit int) (TemplatePage, error) {
	_ = ctx
	unlock := atomicfile.RLock(atomicfile.Key(p.ConfigPath))
	defer unlock()

	var sections []string
	if section != "" {
		sec, err := templatableSection(section)
		if err != nil {
			return TemplatePage{}, err
		}
		sections = []string{sec.ID}
	} else {
		sections = templatableSectionIDs()
	}

	type keyed struct {
		row TemplateRow
		key string
	}
	var rows []keyed
	for _, secID := range sections {
		sec, _ := caddyconfig.SectionByID(secID)
		order := sectionOrder(secID)
		entries, err := os.ReadDir(p.sectionTemplatesDir(secID))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return TemplatePage{}, err
		}
		for _, e := range entries {
			n, ok := servedTemplateName(e)
			if !ok {
				continue
			}
			data, err := os.ReadFile(p.templatePath(secID, n))
			if err != nil {
				continue // removed between scan and read
			}
			rows = append(rows, keyed{row: s.templateRow(p, sec, n, data), key: fmt.Sprintf("%03d:%s", order, n)})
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

	page := TemplatePage{Data: []TemplateRow{}, NextCursor: next}
	for _, k := range rows[start:end] {
		page.Data = append(page.Data, k.row)
	}
	return page, nil
}

// GetTemplate returns one template's detail. section is checked before the name;
// a missing file (or syntactically bad name) is ErrNotFound.
func (s *Store) GetTemplate(ctx context.Context, p Paths, section, name string) (TemplateDetail, error) {
	_ = ctx
	unlock := atomicfile.RLock(atomicfile.Key(p.ConfigPath))
	defer unlock()

	sec, err := templatableSection(section)
	if err != nil {
		return TemplateDetail{}, err
	}
	if !ValidTemplateName(name) {
		return TemplateDetail{}, ErrNotFound
	}
	data, err := os.ReadFile(p.templatePath(sec.ID, name))
	if err != nil {
		if os.IsNotExist(err) {
			return TemplateDetail{}, ErrNotFound
		}
		return TemplateDetail{}, err
	}
	lr := caddyconfig.LintFragment(sec.ID, name, data, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
	return s.buildTemplateDetail(p, sec, name, data, lr)
}

// ValidateTemplate lints a candidate fragment in section scope and returns the
// issues. It writes nothing and needs no token; name is the fragment name (the
// sitename for a sites fragment).
func (s *Store) ValidateTemplate(ctx context.Context, p Paths, section, name string, values any) ([]caddyconfig.Issue, error) {
	_ = ctx
	unlock := atomicfile.RLock(atomicfile.Key(p.ConfigPath))
	defer unlock()

	sec, err := templatableSection(section)
	if err != nil {
		return nil, err
	}
	tname := SanitizeName(name)
	vals, issues := SanitizeValues(sec, values)
	vn, err := yamledit.FromValue(vals)
	if err != nil {
		return nil, err
	}
	if sec.Kind == caddyconfig.KindList && tname != "" {
		setFragmentSitename(vn, sec.KeyField, tname)
	}
	frag, err := yamledit.Fragment(vn, "")
	if err != nil {
		return nil, err
	}
	lr := caddyconfig.LintFragment(sec.ID, tname, frag, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
	out := append([]caddyconfig.Issue{}, issues...)
	return append(out, lr.Issues...), nil
}

// --- writes (each a locked mutation; token is the template file's sha256) ---

// CreateTemplate adds a new template. The value comes from Values or from a copy
// of CopyOf in the same section; for sites the sitename follows the name.
// LintFragment errors return *ValidationError; warnings are returned.
func (s *Store) CreateTemplate(ctx context.Context, p Paths, section string, in TemplateInput) (TemplateDetail, error) {
	sec, err := templatableSection(section)
	if err != nil {
		return TemplateDetail{}, err
	}
	var detail TemplateDetail
	err = s.mutate(p, func(_ *storeState) error {
		d, err := s.createTemplate(p, sec, in)
		if err != nil {
			return err
		}
		detail = d
		return nil
	})
	if err != nil {
		return TemplateDetail{}, err
	}
	return detail, nil
}

func (s *Store) createTemplate(p Paths, sec caddyconfig.Section, in TemplateInput) (TemplateDetail, error) {
	name := SanitizeName(in.Name)
	if !ValidTemplateName(name) {
		return TemplateDetail{}, ErrInvalidName
	}

	var (
		valueNode *yaml.Node
		note      string
	)
	if in.CopyOf != nil {
		src := SanitizeName(*in.CopyOf)
		if !ValidTemplateName(src) {
			return TemplateDetail{}, ErrNotFound
		}
		sdata, err := os.ReadFile(p.templatePath(sec.ID, src))
		if err != nil {
			if os.IsNotExist(err) {
				return TemplateDetail{}, ErrNotFound
			}
			return TemplateDetail{}, err
		}
		vn, n, err := yamledit.ParseFragment(sdata)
		if err != nil {
			return TemplateDetail{}, err
		}
		valueNode, note = vn, n
	} else {
		vals, issues := SanitizeValues(sec, in.Values)
		if len(issues) > 0 {
			return TemplateDetail{}, &ValidationError{Issues: issues}
		}
		vn, err := yamledit.FromValue(vals)
		if err != nil {
			return TemplateDetail{}, err
		}
		valueNode = vn
	}
	if in.Note != nil {
		n, err := SanitizeSingleLine(*in.Note, maxNoteLen)
		if err != nil {
			return TemplateDetail{}, &ValidationError{Issues: []caddyconfig.Issue{tooLongIssue("note", n, maxNoteLen)}}
		}
		note = n
	}
	if sec.Kind == caddyconfig.KindList {
		setFragmentSitename(valueNode, sec.KeyField, name)
	}

	frag, err := yamledit.Fragment(valueNode, note)
	if err != nil {
		return TemplateDetail{}, err
	}
	lr := caddyconfig.LintFragment(sec.ID, name, frag, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
	if lr.HasErrors() {
		return TemplateDetail{}, &ValidationError{Issues: lr.Issues}
	}
	if err := os.MkdirAll(p.sectionTemplatesDir(sec.ID), 0o700); err != nil {
		return TemplateDetail{}, err
	}
	if err := atomicfile.WriteExclusive(p.templatePath(sec.ID, name), frag, 0o600); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return TemplateDetail{}, ErrTemplateExists
		}
		return TemplateDetail{}, err
	}
	return s.buildTemplateDetail(p, sec, name, frag, lr)
}

// UpdateTemplate edits one template. A different Name renames the file (the
// target must not exist; the sites sitename follows). Values are applied as a
// field-level patch so comments on untouched keys survive.
func (s *Store) UpdateTemplate(ctx context.Context, p Paths, section, name string, in TemplateInput) (TemplateDetail, error) {
	sec, err := templatableSection(section)
	if err != nil {
		return TemplateDetail{}, err
	}
	var detail TemplateDetail
	err = s.mutate(p, func(_ *storeState) error {
		d, err := s.updateTemplate(p, sec, name, in)
		if err != nil {
			return err
		}
		detail = d
		return nil
	})
	if err != nil {
		return TemplateDetail{}, err
	}
	return detail, nil
}

func (s *Store) updateTemplate(p Paths, sec caddyconfig.Section, name string, in TemplateInput) (TemplateDetail, error) {
	if !ValidTemplateName(name) {
		return TemplateDetail{}, ErrNotFound
	}
	path := p.templatePath(sec.ID, name)
	cur, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return TemplateDetail{}, ErrNotFound
		}
		return TemplateDetail{}, err
	}
	if sha256Hex(cur) != in.IfMatchSHA256 {
		return TemplateDetail{}, ErrConflict
	}
	valueNode, note, err := yamledit.ParseFragment(cur)
	if err != nil {
		return TemplateDetail{}, err
	}

	newName := name
	if in.Name != "" {
		nn := SanitizeName(in.Name)
		if !ValidTemplateName(nn) {
			return TemplateDetail{}, ErrInvalidName
		}
		newName = nn
	}

	// Wrap the fragment in a synthetic root at the section's path, patch it there
	// so comments on untouched keys survive, then unwrap with Fragment.
	root, err := yamledit.Parse([]byte("{}\n"))
	if err != nil {
		return TemplateDetail{}, err
	}
	loc := yamledit.Locator{Section: sec.ID, Name: name}
	if err := yamledit.Insert(root, loc, valueNode, note); err != nil {
		return TemplateDetail{}, err
	}
	vals, issues := SanitizeValues(sec, in.Values)
	if len(issues) > 0 {
		return TemplateDetail{}, &ValidationError{Issues: issues}
	}
	// A sites fragment's key field names it; keep the current name through the
	// patch (the rename below updates it) so Patch does not drop it.
	if sec.Kind == caddyconfig.KindList {
		if m, ok := vals.(map[string]any); ok {
			m[sec.KeyField] = name
		}
	}
	var notePtr *string
	if in.Note != nil {
		n, err := SanitizeSingleLine(*in.Note, maxNoteLen)
		if err != nil {
			return TemplateDetail{}, &ValidationError{Issues: []caddyconfig.Issue{tooLongIssue("note", n, maxNoteLen)}}
		}
		notePtr = &n
	}
	if _, err := yamledit.Patch(root, loc, vals, notePtr); err != nil {
		return TemplateDetail{}, err
	}
	if newName != name {
		if _, err := yamledit.Rename(root, loc, newName, nil); err != nil {
			if errors.Is(err, yamledit.ErrExists) {
				return TemplateDetail{}, ErrTemplateExists
			}
			return TemplateDetail{}, err
		}
	}
	entry, ok := yamledit.Find(root, yamledit.Locator{Section: sec.ID, Name: newName})
	if !ok {
		return TemplateDetail{}, ErrNotFound
	}
	frag, err := yamledit.Fragment(entry.Value, yamledit.Note(entry))
	if err != nil {
		return TemplateDetail{}, err
	}
	lr := caddyconfig.LintFragment(sec.ID, newName, frag, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
	if lr.HasErrors() {
		return TemplateDetail{}, &ValidationError{Issues: lr.Issues}
	}

	newPath := p.templatePath(sec.ID, newName)
	if newName != name {
		if fileExists(newPath) {
			return TemplateDetail{}, ErrTemplateExists
		}
		// A rename moves the file (data preserved, never unlinked); the content is
		// then overwritten in place with the patched fragment.
		if err := os.Rename(path, newPath); err != nil {
			return TemplateDetail{}, err
		}
	}
	if err := atomicfile.Write(newPath, frag, 0o600); err != nil {
		return TemplateDetail{}, err
	}
	return s.buildTemplateDetail(p, sec, newName, frag, lr)
}

// DeleteTemplate moves a template file to the trash (soft delete). The token is
// the template file's sha256.
func (s *Store) DeleteTemplate(ctx context.Context, p Paths, section, name, ifMatch string) (trashed string, err error) {
	sec, err := templatableSection(section)
	if err != nil {
		return "", err
	}
	var rel string
	e := s.mutate(p, func(_ *storeState) error {
		if !ValidTemplateName(name) {
			return ErrNotFound
		}
		path := p.templatePath(sec.ID, name)
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return ErrNotFound
			}
			return err
		}
		if sha256Hex(data) != ifMatch {
			return ErrConflict
		}
		rel, err = s.trashMove(p, "template", sec.ID+"-"+name, path)
		return err
	})
	if e != nil {
		return "", e
	}
	return rel, nil
}

// --- helpers ---

// servedTemplateName returns the template stem of a directory entry when it is a
// regular *.yaml file whose stem matches the template name grammar.
func servedTemplateName(e os.DirEntry) (string, bool) {
	if !e.Type().IsRegular() {
		return "", false
	}
	stem, ok := cutYAML(e.Name())
	if !ok || !ValidTemplateName(stem) {
		return "", false
	}
	return stem, true
}

func cutYAML(name string) (string, bool) {
	if len(name) > len(".yaml") && name[len(name)-len(".yaml"):] == ".yaml" {
		return name[:len(name)-len(".yaml")], true
	}
	return "", false
}

// templateRow builds one list row from the template file's bytes.
func (s *Store) templateRow(p Paths, sec caddyconfig.Section, name string, data []byte) TemplateRow {
	_, note, _ := yamledit.ParseFragment(data)
	lr := caddyconfig.LintFragment(sec.ID, name, data, caddyconfig.LintOptions{JailBase: p.JailBase, DocChecks: caddyconfig.DocChecksError})
	row := TemplateRow{
		Section: sec.ID, Name: name, SHA256: sha256Hex(data), Note: note,
		Valid: !lr.HasErrors(), IssueCount: len(lr.Issues),
	}
	if info, err := os.Stat(p.templatePath(sec.ID, name)); err == nil {
		row.Mtime = info.ModTime().UTC()
	}
	return row
}

// buildTemplateDetail builds one template's detail from its bytes and a lint
// result already computed for it.
func (s *Store) buildTemplateDetail(p Paths, sec caddyconfig.Section, name string, data []byte, lr caddyconfig.LintResult) (TemplateDetail, error) {
	value, note, err := yamledit.ParseFragment(data)
	if err != nil {
		return TemplateDetail{}, err
	}
	row := TemplateRow{
		Section: sec.ID, Name: name, SHA256: sha256Hex(data), Note: note,
		Valid: !lr.HasErrors(), IssueCount: len(lr.Issues),
	}
	if info, err := os.Stat(p.templatePath(sec.ID, name)); err == nil {
		row.Mtime = info.ModTime().UTC()
	}
	return TemplateDetail{
		TemplateRow: row,
		Values:      yamledit.Value(value),
		YAML:        string(data),
		Issues:      lr.Issues,
	}, nil
}

// setFragmentSitename sets (or prepends) the key field of a sites fragment so the
// stored sitename follows the template name.
func setFragmentSitename(node *yaml.Node, keyField, name string) {
	if node == nil || node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == keyField {
			node.Content[i+1] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}
			return
		}
	}
	node.Content = append([]*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: keyField},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: name},
	}, node.Content...)
}
