package yamledit

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"gopkg.in/yaml.v3"
)

// Patch merges values into one object, field by field, preserving the nodes and
// comments of everything it does not change.
//
//   - A key whose new value equals the existing decoded value is left untouched.
//   - A changed scalar replaces only the value node; the key and its comments stay.
//   - A new catalogue key is appended in catalogue field order relative to the
//     other new keys.
//   - A catalogue key absent from values (or null) is removed with its comments;
//     keys outside the section's catalogue are never removed.
//   - A list value that changed is replaced whole; an unchanged list is untouched.
//   - For matchers, values may be a list of clauses or {name, clauses}; the
//     existing form is kept unless the shape itself changed.
//   - note nil leaves the head comment alone; non-nil sets or clears it.
func Patch(root *yaml.Node, loc Locator, values any, note *string) (PatchResult, error) {
	var res PatchResult
	l, err := locate(root, loc)
	if err != nil {
		return res, err
	}
	sec := l.section
	if sec.ID == "matchers" {
		if err := patchMatcher(l, values); err != nil {
			return res, err
		}
	} else {
		m, ok := values.(map[string]any)
		if !ok {
			return res, fmt.Errorf("yamledit: values for %s must be an object, got %T", sec.ID, values)
		}
		mergeMapping(l.value, m, sec.Fields)
	}
	if note != nil {
		setNote(l, *note)
	}
	res.StyleChanged = styleChanges(root)
	return res, nil
}

// patchMatcher keeps the existing matcher form (bare clause list or legacy
// {name, clauses} object) unless the shape of values changed.
func patchMatcher(l *located, values any) error {
	existing := l.value
	switch v := values.(type) {
	case []any:
		if existing.Kind == yaml.SequenceNode {
			if !equalValue(Value(existing), v) {
				nn, err := FromValue(v)
				if err != nil {
					return err
				}
				replaceValue(l, nn)
			}
			return nil
		}
		nn, err := FromValue(v) // shape change: object -> list
		if err != nil {
			return err
		}
		replaceValue(l, nn)
		return nil
	case map[string]any:
		if existing.Kind == yaml.MappingNode {
			mergeMapping(existing, v, l.section.Fields)
			return nil
		}
		nn, err := FromValue(v) // shape change: list -> object
		if err != nil {
			return err
		}
		replaceValue(l, nn)
		return nil
	default:
		return fmt.Errorf("yamledit: matcher values must be a list or object, got %T", values)
	}
}

// replaceValue swaps the located object's value node in its container.
func replaceValue(l *located, nn *yaml.Node) {
	if l.container != nil && l.valIdx >= 0 {
		l.container.Content[l.valIdx] = nn
	}
	l.value = nn
}

// setNote sets or clears the object's head comment.
func setNote(l *located, note string) {
	target := l.noteNode()
	if target == nil {
		return
	}
	target.HeadComment = commentize(note)
}

// mergeMapping merges values into a mapping node. fields is the catalogue field
// list for the object (nil means every key is form-managed, as for a free-form
// object).
func mergeMapping(node *yaml.Node, values map[string]any, fields []caddyconfig.Field) {
	if node.Kind != yaml.MappingNode {
		return
	}
	managed := fieldKeySet(fields)
	kept := make([]*yaml.Node, 0, len(node.Content))
	existing := make(map[string]bool, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		k, v := node.Content[i], node.Content[i+1]
		key := k.Value
		existing[key] = true
		nv, inValues := values[key]
		switch {
		case !inValues || nv == nil:
			// Removal only applies to form-managed keys; unknown / sibling keys stay.
			if managed == nil || managed[key] {
				continue
			}
			kept = append(kept, k, v)
		default:
			kept = append(kept, k, mergeValue(v, nv, fields, key))
		}
	}
	node.Content = kept

	// Append new keys in catalogue field order relative to each other.
	var added []string
	for key, nv := range values {
		if existing[key] || nv == nil {
			continue
		}
		added = append(added, key)
	}
	sort.SliceStable(added, func(i, j int) bool {
		oi, oj := fieldOrder(fields, added[i]), fieldOrder(fields, added[j])
		if oi != oj {
			return oi < oj
		}
		return added[i] < added[j]
	})
	for _, key := range added {
		vn, err := FromValue(values[key])
		if err != nil {
			continue
		}
		node.Content = append(node.Content, scalarNode(key), vn)
	}
}

// mergeValue returns the value node for a key: the existing node when unchanged,
// the recursively merged node for an object, or a fresh node for a changed
// scalar / list / shape.
func mergeValue(existing *yaml.Node, nv any, parentFields []caddyconfig.Field, key string) *yaml.Node {
	if equalValue(Value(existing), nv) {
		return existing
	}
	if existing.Kind == yaml.MappingNode {
		if m, ok := nv.(map[string]any); ok {
			mergeMapping(existing, m, nestedFields(parentFields, key))
			return existing
		}
	}
	nn, err := FromValue(nv)
	if err != nil {
		return existing
	}
	return nn
}

// styleChanges emits the tree, re-parses it, and reports the paths of scalars
// whose emit style differs — e.g. a block scalar yaml.v3 re-emits double-quoted
// because one of its lines ends in a space.
func styleChanges(root *yaml.Node) []string {
	out, err := Emit(root)
	if err != nil {
		return nil
	}
	reparsed, err := Parse(out)
	if err != nil {
		return nil
	}
	var changes []string
	collectStyleChanges(root, reparsed, "", &changes)
	return changes
}

func collectStyleChanges(a, b *yaml.Node, path string, out *[]string) {
	if a == nil || b == nil || a.Kind != b.Kind {
		return
	}
	switch a.Kind {
	case yaml.DocumentNode:
		if len(a.Content) > 0 && len(b.Content) > 0 {
			collectStyleChanges(a.Content[0], b.Content[0], path, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(a.Content) && i+1 < len(b.Content); i += 2 {
			collectStyleChanges(a.Content[i+1], b.Content[i+1], joinPath(path, a.Content[i].Value), out)
		}
	case yaml.SequenceNode:
		for i := 0; i < len(a.Content) && i < len(b.Content); i++ {
			collectStyleChanges(a.Content[i], b.Content[i], fmt.Sprintf("%s[%d]", path, i), out)
		}
	case yaml.ScalarNode:
		if a.Style != b.Style {
			*out = append(*out, path)
		}
	case yaml.AliasNode:
		// leaf
	}
}

func joinPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

// --- field helpers over the catalogue ---

// fieldKeySet returns the set of catalogue field keys, or nil (manage every
// key) for a free-form object.
func fieldKeySet(fields []caddyconfig.Field) map[string]bool {
	if fields == nil {
		return nil
	}
	s := make(map[string]bool, len(fields))
	for _, f := range fields {
		s[f.Key] = true
	}
	return s
}

// fieldOrder is the catalogue position of key, or a large value when the key is
// not a catalogue field (appended after, alphabetically among themselves).
func fieldOrder(fields []caddyconfig.Field, key string) int {
	for i, f := range fields {
		if f.Key == key {
			return i
		}
	}
	return len(fields) + 1_000_000
}

// nestedFields returns the catalogue fields of the object under key, the first
// object variant's fields for a one_of, or nil for a free-form / unknown key.
func nestedFields(fields []caddyconfig.Field, key string) []caddyconfig.Field {
	for _, f := range fields {
		if f.Key != key {
			continue
		}
		if len(f.Fields) > 0 {
			return f.Fields
		}
		for _, v := range f.Variants {
			if len(v.Fields) > 0 {
				return v.Fields
			}
		}
		return nil
	}
	return nil
}

// equalValue compares two JSON-able values, treating all numbers as equal when
// numerically equal.
func equalValue(a, b any) bool {
	return reflect.DeepEqual(normalize(a), normalize(b))
}

func normalize(v any) any {
	switch x := v.(type) {
	case int:
		return float64(x)
	case int8:
		return float64(x)
	case int16:
		return float64(x)
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case uint:
		return float64(x)
	case uint8:
		return float64(x)
	case uint16:
		return float64(x)
	case uint32:
		return float64(x)
	case uint64:
		return float64(x)
	case float32:
		return float64(x)
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = normalize(x[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k := range x {
			out[k] = normalize(x[k])
		}
		return out
	default:
		return v
	}
}
