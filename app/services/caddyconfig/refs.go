package caddyconfig

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Reference kinds.
const (
	RefField   = "field"    // the field holds the key of the target
	RefGlob    = "glob"     // a matchers_templates pattern that matches the key of the target
	RefAtName  = "at_name"  // @name in a matcher-valued field
	RefRawText = "raw_text" // @name inside custom_config text
)

// Ref is one reference from a field of the document to a named object.
type Ref struct {
	FromPath      string // object holding the field, e.g. sites[2].handle[0]
	Field         string // e.g. reverse_proxy_template
	TargetSection string // headers, filters, matchers, reverse_proxy, sites
	TargetName    string // map key or sitename
	Kind          string // field, glob, at_name, raw_text
	Rewritable    bool   // true only for Kind field and for at_name in a single-value field
	Line, Column  int    // of the value that holds the reference
}

// MatcherIdentity is the two names of a matcher profile: the key it is filed
// under, which matchers_templates lists use, and the name Caddy knows it by,
// which @name uses.
type MatcherIdentity struct{ Key, AtName string }

// MatcherIdentities returns the identity of every matcher profile, sorted by
// key. A profile written as a bare clause list, or as an object without a
// name, has its key as at-name (as in caddycompile.generateMatchers).
func MatcherIdentities(doc *Document) []MatcherIdentity {
	if doc == nil {
		return nil
	}
	out := make([]MatcherIdentity, 0, len(doc.Matchers))
	for key, m := range doc.Matchers {
		atName := strings.TrimSpace(m.Name)
		if atName == "" {
			atName = key
		}
		out = append(out, MatcherIdentity{Key: key, AtName: atName})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// References lists who references what in a document, in document order
// within each section. root is the node tree doc was decoded from, as in
// LintResult. A reference by key is reported whether or not its target
// exists; a glob or an @name is reported once per matcher it resolves to,
// under that matcher's key. Without doc there are no matcher names, so only
// the references by key are found.
//
// custom_caddyfile is a file path and is not read for @name.
func References(doc *Document, root *yaml.Node) []Ref {
	var keys []string
	owners := map[string][]string{} // at-name to the keys of the matchers that carry it
	for _, id := range MatcherIdentities(doc) {
		keys = append(keys, id.Key)
		owners[id.AtName] = append(owners[id.AtName], id.Key)
	}

	var out []Ref
	seen := map[Ref]bool{}
	walkFields(root, func(objPath string, f Field, v *yaml.Node) {
		add := func(at *yaml.Node, section, name, kind string, rewritable bool) {
			ref := Ref{
				FromPath: objPath, Field: f.Key, TargetSection: section, TargetName: name,
				Kind: kind, Rewritable: rewritable, Line: at.Line, Column: at.Column,
			}
			if !seen[ref] {
				seen[ref] = true
				out = append(out, ref)
			}
		}
		glob := func(at *yaml.Node, pattern string) {
			for _, key := range keys {
				if ok, _ := path.Match(pattern, key); ok {
					add(at, "matchers", key, RefGlob, false)
				}
			}
		}
		atNames := func(kind string) {
			value, ok := scalarText(v)
			if !ok {
				return
			}
			for _, name := range atTokens(value) {
				for _, key := range owners[name] {
					add(v, "matchers", key, kind, kind == RefAtName && strings.TrimSpace(value) == "@"+name)
				}
			}
		}

		target := refTarget(f)
		switch {
		case target != "" && v.Kind == yaml.SequenceNode && f.Type != FieldRef:
			for _, item := range v.Content {
				name, ok := scalarText(item)
				switch name = strings.TrimSpace(name); {
				case !ok:
				case target == "matchers" && strings.ContainsAny(name, "*?"):
					glob(item, name)
				default:
					add(item, target, name, RefField, true)
				}
			}
		case target != "" && f.Type == FieldRef:
			if name, ok := scalarText(v); ok {
				add(v, target, strings.TrimSpace(name), RefField, true)
			}
		case target == "matchers":
			// matchers_templates as one string: a pattern over the matcher keys.
			if pattern, ok := scalarText(v); ok {
				glob(v, strings.TrimSpace(pattern))
			}
		case isMatcherField(f):
			atNames(RefAtName)
		case f.Type == FieldText:
			atNames(RefRawText)
		}
	})
	return out
}

// refTarget returns the section a field's values name objects of: the
// RefTarget of a ref or ref_list, or of the ref_list variant of a one_of
// (matchers_templates, honeypot.sites).
func refTarget(f Field) string {
	if f.RefTarget != "" {
		return f.RefTarget
	}
	for _, v := range f.Variants {
		if v.Type == FieldRefList {
			return v.RefTarget
		}
	}
	return ""
}

// isMatcherField reports whether a field's value is the matcher token of a
// Caddy directive, where @name stands for a named matcher.
func isMatcherField(f Field) bool {
	return f.Key == "matcher" || f.Key == "response_matcher"
}

// atTokens returns the names of the white-space separated tokens of the form
// @name. "user@host" is not one.
func atTokens(s string) []string {
	var out []string
	for _, tok := range strings.Fields(s) {
		if len(tok) > 1 && tok[0] == '@' {
			out = append(out, tok[1:])
		}
	}
	return out
}

// scalarText returns the text of a scalar that holds one; a null, a blank
// string, an alias and a collection hold none.
func scalarText(n *yaml.Node) (string, bool) {
	if n.Kind != yaml.ScalarNode || n.Tag == "!!null" || strings.TrimSpace(n.Value) == "" {
		return "", false
	}
	return n.Value, true
}

// walkFields calls visit for every value in the document that the catalogue
// has a field for, with the path of the object holding it. Alias nodes are
// leaves: it never follows one.
func walkFields(root *yaml.Node, visit func(objPath string, f Field, v *yaml.Node)) {
	top := documentMapping(root)
	if top == nil {
		return
	}
	for _, sec := range Catalog() {
		n := top
		if sec.YAMLPath != "" {
			for _, key := range strings.Split(sec.YAMLPath, ".") {
				if _, n = mapEntry(n, key); n == nil {
					break
				}
			}
		}
		switch {
		case n == nil:
		case sec.Kind == KindSingleton:
			walkObject(n, sec.YAMLPath, sec.Fields, visit)
		case sec.Kind == KindMap && n.Kind == yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				walkObject(n.Content[i+1], sec.YAMLPath+"."+n.Content[i].Value, sec.Fields, visit)
			}
		case sec.Kind == KindList && n.Kind == yaml.SequenceNode:
			for i, item := range n.Content {
				walkObject(item, fmt.Sprintf("%s[%d]", sec.YAMLPath, i), sec.Fields, visit)
			}
		}
	}
}

func walkObject(n *yaml.Node, objPath string, fields []Field, visit func(string, Field, *yaml.Node)) {
	if n.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		for _, f := range fields {
			if f.Key != k.Value {
				continue
			}
			visit(objPath, f, v)
			nested := append([]Field{f}, f.Variants...) // a one_of nests through its variants
			for _, nf := range nested {
				walkNested(v, joinPath(objPath, f.Key), nf, visit)
			}
			break
		}
	}
}

// walkNested descends into the objects a field holds, when the value has the
// shape the field (or one_of variant) describes.
func walkNested(v *yaml.Node, fieldPath string, f Field, visit func(string, Field, *yaml.Node)) {
	switch {
	case len(f.Fields) == 0:
	case f.Type == FieldObject:
		walkObject(v, fieldPath, f.Fields, visit)
	case (f.Type == FieldObjectList || f.Type == FieldClauses) && v.Kind == yaml.SequenceNode:
		for i, item := range v.Content {
			walkObject(item, fmt.Sprintf("%s[%d]", fieldPath, i), f.Fields, visit)
		}
	}
}

// documentMapping returns the mapping a document node holds, or nil.
func documentMapping(root *yaml.Node) *yaml.Node {
	if root != nil && root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	if root == nil || root.Kind != yaml.MappingNode {
		return nil
	}
	return root
}

// mapEntry returns the key and value nodes of key in a mapping, the last
// when it is set more than once (the one the decoders keep), or nil.
func mapEntry(n *yaml.Node, key string) (k, v *yaml.Node) {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			k, v = n.Content[i], n.Content[i+1]
		}
	}
	return k, v
}

func joinPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}
