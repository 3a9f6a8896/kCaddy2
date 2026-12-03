package yamledit

import (
	"fmt"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"gopkg.in/yaml.v3"
)

// Insert adds a new object named loc.Name to a section. A duplicate name returns
// ErrExists. For a map section whose path is missing, the path is created.
func Insert(root *yaml.Node, loc Locator, value *yaml.Node, note string) error {
	top := rootMapping(root)
	if top == nil {
		return ErrNotMapping
	}
	sec, ok := caddyconfig.SectionByID(loc.Section)
	if !ok {
		return ErrNotFound
	}
	switch sec.Kind {
	case caddyconfig.KindSingleton:
		if sec.YAMLPath == "" {
			return ErrExists // the document always exists
		}
		if _, vi := keyIndex(top, sec.YAMLPath); vi >= 0 {
			return ErrExists
		}
		kn := scalarNode(sec.YAMLPath)
		kn.HeadComment = commentize(note)
		top.Content = append(top.Content, kn, value)
		return nil
	case caddyconfig.KindMap:
		m := ensureMapping(top, sec.YAMLPath)
		if _, vi := keyIndex(m, loc.Name); vi >= 0 {
			return ErrExists
		}
		kn := scalarNode(loc.Name)
		kn.HeadComment = commentize(note)
		m.Content = append(m.Content, kn, value)
		return nil
	case caddyconfig.KindList:
		seq := ensureSequence(top, sec.YAMLPath)
		if strings.TrimSpace(loc.Name) != "" && len(sitenameIndices(seq, sec.KeyField, loc.Name)) > 0 {
			return ErrExists
		}
		value.HeadComment = commentize(note)
		seq.Content = append(seq.Content, value)
		return nil
	}
	return ErrNotFound
}

// Remove deletes the addressed object and returns its value node and head
// comment. A missing object returns ErrNotFound; a duplicated sites name returns
// ErrAmbiguous. The document and singletons cannot be removed.
func Remove(root *yaml.Node, loc Locator) (*yaml.Node, string, error) {
	l, err := locate(root, loc)
	if err != nil {
		return nil, "", err
	}
	sec := l.section
	switch sec.Kind {
	case caddyconfig.KindSingleton:
		if sec.YAMLPath == "" {
			return nil, "", ErrNotFound
		}
		note := decommentize(l.keyNode.HeadComment)
		val := l.value
		l.container.Content = append(l.container.Content[:l.keyIdx], l.container.Content[l.valIdx+1:]...)
		return val, note, nil
	case caddyconfig.KindMap:
		note := decommentize(l.keyNode.HeadComment)
		val := l.value
		l.container.Content = append(l.container.Content[:l.keyIdx], l.container.Content[l.valIdx+1:]...)
		return val, note, nil
	case caddyconfig.KindList:
		note := decommentize(l.value.HeadComment)
		val := l.value
		l.container.Content = append(l.container.Content[:l.index], l.container.Content[l.index+1:]...)
		return val, note, nil
	}
	return nil, "", ErrNotFound
}

// Rename changes an object's name and rewrites the references that point at it.
// Map sections change the key; sites sets sitename; singletons cannot be renamed.
// A duplicate target name returns ErrExists. Every ref with Rewritable true that
// targets the old name is rewritten (scalar value replacement only); the rest
// (glob, raw text, non-single-value at-name) are returned in Unrewritten. When a
// matcher carries an explicit name, renaming the key leaves its at-name
// unchanged, so at_name refs are neither rewritten nor reported.
func Rename(root *yaml.Node, loc Locator, newName string, refs []caddyconfig.Ref) (RenameResult, error) {
	var res RenameResult
	l, err := locate(root, loc)
	if err != nil {
		return res, err
	}
	sec := l.section
	oldName := l.name
	switch sec.Kind {
	case caddyconfig.KindSingleton:
		return res, fmt.Errorf("yamledit: section %q cannot be renamed", sec.ID)
	case caddyconfig.KindMap:
		if _, vi := keyIndex(l.container, newName); vi >= 0 {
			return res, ErrExists
		}
		l.keyNode.Value = newName
	case caddyconfig.KindList:
		if len(sitenameIndices(l.container, sec.KeyField, newName)) > 0 {
			return res, ErrExists
		}
		setSitename(l.value, sec.KeyField, newName)
	}

	explicitName := sec.ID == "matchers" && hasExplicitMatcherName(l.value)
	for _, ref := range refs {
		if ref.TargetSection != loc.Section || ref.TargetName != oldName {
			continue
		}
		if ref.Kind == caddyconfig.RefAtName && explicitName {
			continue // at-name unchanged: neither rewritten nor reported
		}
		if ref.Rewritable && rewriteRef(root, ref, oldName, newName) {
			res.Rewritten++
		} else {
			res.Unrewritten = append(res.Unrewritten, ref)
		}
	}
	return res, nil
}

// ensureMapping follows (creating missing) a dotted path to a mapping node.
func ensureMapping(top *yaml.Node, path string) *yaml.Node {
	cur := top
	for _, seg := range strings.Split(path, ".") {
		_, vi := keyIndex(cur, seg)
		if vi >= 0 && cur.Content[vi].Kind == yaml.MappingNode {
			cur = cur.Content[vi]
			continue
		}
		nm := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if vi >= 0 {
			cur.Content[vi] = nm
		} else {
			cur.Content = append(cur.Content, scalarNode(seg), nm)
		}
		cur = nm
	}
	return cur
}

// ensureSequence follows (creating missing) a dotted path to a sequence node.
// All but the last segment are mappings; the last is the sequence.
func ensureSequence(top *yaml.Node, path string) *yaml.Node {
	segs := strings.Split(path, ".")
	cur := top
	for i, seg := range segs {
		last := i == len(segs)-1
		_, vi := keyIndex(cur, seg)
		if last {
			if vi >= 0 && cur.Content[vi].Kind == yaml.SequenceNode {
				return cur.Content[vi]
			}
			ns := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			if vi >= 0 {
				cur.Content[vi] = ns
			} else {
				cur.Content = append(cur.Content, scalarNode(seg), ns)
			}
			return ns
		}
		if vi >= 0 && cur.Content[vi].Kind == yaml.MappingNode {
			cur = cur.Content[vi]
			continue
		}
		nm := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if vi >= 0 {
			cur.Content[vi] = nm
		} else {
			cur.Content = append(cur.Content, scalarNode(seg), nm)
		}
		cur = nm
	}
	return nil
}

// setSitename sets (or appends) the key field of a list item.
func setSitename(item *yaml.Node, keyField, name string) {
	if item == nil || item.Kind != yaml.MappingNode {
		return
	}
	if _, vi := keyIndex(item, keyField); vi >= 0 {
		item.Content[vi].Value = name
		return
	}
	item.Content = append(item.Content, scalarNode(keyField), scalarNode(name))
}

// hasExplicitMatcherName reports whether a matcher value is the legacy object
// form with a non-empty name.
func hasExplicitMatcherName(value *yaml.Node) bool {
	if value == nil || value.Kind != yaml.MappingNode {
		return false
	}
	_, vi := keyIndex(value, "name")
	if vi < 0 {
		return false
	}
	n := value.Content[vi]
	return n.Kind == yaml.ScalarNode && strings.TrimSpace(n.Value) != ""
}

// rewriteRef replaces the scalar that holds a reference, in place. It succeeds
// only when the scalar at the ref's position still holds the expected token.
func rewriteRef(root *yaml.Node, ref caddyconfig.Ref, oldName, newName string) bool {
	want, repl := oldName, newName
	if ref.Kind == caddyconfig.RefAtName {
		want, repl = "@"+oldName, "@"+newName
	}
	n := findScalarAt(root, ref.Line, ref.Column)
	if n == nil || strings.TrimSpace(n.Value) != want {
		return false
	}
	n.Value = repl
	return true
}

// findScalarAt returns the first scalar node at a parse position. Alias nodes
// are leaves and are never followed.
func findScalarAt(n *yaml.Node, line, column int) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.ScalarNode {
		if n.Line == line && n.Column == column {
			return n
		}
		return nil
	}
	if n.Kind == yaml.AliasNode {
		return nil
	}
	for _, c := range n.Content {
		if got := findScalarAt(c, line, column); got != nil {
			return got
		}
	}
	return nil
}
