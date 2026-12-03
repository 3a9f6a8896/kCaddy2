package yamledit

import (
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"gopkg.in/yaml.v3"
)

// located is the resolved position of one object, enough to read, replace or
// delete it.
type located struct {
	section   caddyconfig.Section
	name      string
	index     int        // sites index; -1 otherwise
	container *yaml.Node // mapping (map/singleton) or sequence (sites) holding it; nil for the document
	keyIdx    int        // index of the key node in container.Content; -1 if none
	valIdx    int        // index of the value node in container.Content; -1 for the document
	keyNode   *yaml.Node // map key node; nil for list items and the document
	value     *yaml.Node // the object's value node (the root mapping for the document)
}

// noteNode is the node that carries the object's head comment.
func (l *located) noteNode() *yaml.Node {
	if l.keyNode != nil {
		return l.keyNode
	}
	return l.value
}

// locate resolves a Locator against the tree.
func locate(root *yaml.Node, loc Locator) (*located, error) {
	top := rootMapping(root)
	if top == nil {
		return nil, ErrNotMapping
	}
	sec, ok := caddyconfig.SectionByID(loc.Section)
	if !ok {
		return nil, ErrNotFound
	}
	switch sec.Kind {
	case caddyconfig.KindSingleton:
		if sec.YAMLPath == "" { // the document itself
			return &located{section: sec, name: "default", index: -1, valIdx: -1, keyIdx: -1, value: top}, nil
		}
		ki, vi := keyIndex(top, sec.YAMLPath)
		if vi < 0 {
			return nil, ErrNotFound
		}
		return &located{section: sec, name: "default", index: -1, container: top, keyIdx: ki, valIdx: vi, keyNode: top.Content[ki], value: top.Content[vi]}, nil
	case caddyconfig.KindMap:
		m := navigateMapping(top, sec.YAMLPath)
		if m == nil {
			return nil, ErrNotFound
		}
		ki, vi := keyIndex(m, loc.Name)
		if vi < 0 {
			return nil, ErrNotFound
		}
		return &located{section: sec, name: loc.Name, index: -1, container: m, keyIdx: ki, valIdx: vi, keyNode: m.Content[ki], value: m.Content[vi]}, nil
	case caddyconfig.KindList:
		seq := navigateSequence(top, sec.YAMLPath)
		if seq == nil {
			return nil, ErrNotFound
		}
		if strings.TrimSpace(loc.Name) == "" {
			return nil, ErrNotFound
		}
		idxs := sitenameIndices(seq, sec.KeyField, loc.Name)
		switch {
		case len(idxs) == 0:
			return nil, ErrNotFound
		case len(idxs) > 1:
			return nil, ErrAmbiguous
		}
		i := idxs[0]
		return &located{section: sec, name: loc.Name, index: i, container: seq, keyIdx: -1, valIdx: i, value: seq.Content[i]}, nil
	}
	return nil, ErrNotFound
}

// List returns every object of a section in document order.
func List(root *yaml.Node, section string) ([]Entry, error) {
	top := rootMapping(root)
	if top == nil {
		return nil, ErrNotMapping
	}
	sec, ok := caddyconfig.SectionByID(section)
	if !ok {
		return nil, ErrNotFound
	}
	var out []Entry
	switch sec.Kind {
	case caddyconfig.KindSingleton:
		if sec.YAMLPath == "" {
			return []Entry{{Name: "default", Value: top, Index: -1}}, nil
		}
		ki, vi := keyIndex(top, sec.YAMLPath)
		if vi >= 0 {
			out = append(out, Entry{Name: "default", Key: top.Content[ki], Value: top.Content[vi], Index: -1})
		}
	case caddyconfig.KindMap:
		m := navigateMapping(top, sec.YAMLPath)
		if m == nil {
			return out, nil
		}
		for i := 0; i+1 < len(m.Content); i += 2 {
			out = append(out, Entry{Name: m.Content[i].Value, Key: m.Content[i], Value: m.Content[i+1], Index: -1})
		}
	case caddyconfig.KindList:
		seq := navigateSequence(top, sec.YAMLPath)
		if seq == nil {
			return out, nil
		}
		for i, item := range seq.Content {
			out = append(out, Entry{Name: sitenameOf(item, sec.KeyField), Value: item, Index: i})
		}
	}
	return out, nil
}

// Find returns the entry a Locator addresses. It returns false for a missing
// object, an empty sites name, or a duplicated sites name.
func Find(root *yaml.Node, loc Locator) (Entry, bool) {
	l, err := locate(root, loc)
	if err != nil {
		return Entry{}, false
	}
	return Entry{Name: l.name, Key: l.keyNode, Value: l.value, Index: l.index}, true
}

// Note returns the object's head comment, without the "# " prefix.
func Note(e Entry) string {
	switch {
	case e.Key != nil:
		return decommentize(e.Key.HeadComment)
	case e.Value != nil:
		return decommentize(e.Value.HeadComment)
	default:
		return ""
	}
}

// Names maps each section id to the names of its objects, for diffing. sites
// entries keep their name as found (empty or duplicated).
func Names(root *yaml.Node) map[string][]string {
	out := map[string][]string{}
	for _, sec := range caddyconfig.Catalog() {
		entries, err := List(root, sec.ID)
		if err != nil {
			continue
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name)
		}
		out[sec.ID] = names
	}
	return out
}

// --- navigation helpers (alias nodes are never followed) ---

// keyIndex returns the key and value indices of key in a mapping, or -1, -1.
// When a key repeats, the last pair wins, matching the decoder.
func keyIndex(m *yaml.Node, key string) (ki, vi int) {
	ki, vi = -1, -1
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			ki, vi = i, i+1
		}
	}
	return
}

// navigateMapping follows a dotted path of mapping keys to a mapping node.
func navigateMapping(top *yaml.Node, path string) *yaml.Node {
	cur := top
	for _, seg := range strings.Split(path, ".") {
		_, vi := keyIndex(cur, seg)
		if vi < 0 {
			return nil
		}
		cur = cur.Content[vi]
		if cur.Kind != yaml.MappingNode {
			return nil
		}
	}
	return cur
}

// navigateSequence follows a dotted path to a sequence node.
func navigateSequence(top *yaml.Node, path string) *yaml.Node {
	segs := strings.Split(path, ".")
	cur := top
	for i, seg := range segs {
		_, vi := keyIndex(cur, seg)
		if vi < 0 {
			return nil
		}
		cur = cur.Content[vi]
		if i == len(segs)-1 {
			if cur.Kind != yaml.SequenceNode {
				return nil
			}
			return cur
		}
		if cur.Kind != yaml.MappingNode {
			return nil
		}
	}
	return nil
}

// sitenameOf returns the key field value of a list item, or "" (also for an
// alias item, which is a leaf).
func sitenameOf(item *yaml.Node, keyField string) string {
	if item == nil || item.Kind != yaml.MappingNode {
		return ""
	}
	_, vi := keyIndex(item, keyField)
	if vi < 0 {
		return ""
	}
	v := item.Content[vi]
	if v.Kind != yaml.ScalarNode {
		return ""
	}
	return v.Value
}

// sitenameIndices returns the indices of list items whose key field equals name.
func sitenameIndices(seq *yaml.Node, keyField, name string) []int {
	var out []int
	for i, item := range seq.Content {
		if sitenameOf(item, keyField) == name {
			out = append(out, i)
		}
	}
	return out
}
