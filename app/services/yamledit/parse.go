package yamledit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Parse decodes exactly one YAML document whose root is a mapping. More than one
// document, or a non-mapping root, is an error.
func Parse(data []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var root yaml.Node
	if err := dec.Decode(&root); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: empty document", ErrNotMapping)
		}
		return nil, err
	}
	var next yaml.Node
	switch err := dec.Decode(&next); {
	case err == nil:
		return nil, fmt.Errorf("%w: more than one document", ErrNotMapping)
	case !errors.Is(err, io.EOF):
		return nil, err
	}
	if rootMapping(&root) == nil {
		return nil, ErrNotMapping
	}
	return &root, nil
}

// Emit serialises a node tree with a two-space indent.
func Emit(root *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		_ = enc.Close()
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// FromValue builds a node from JSON-able data (map[string]any, []any, string,
// int, bool, nil, float64).
func FromValue(v any) (*yaml.Node, error) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	return &n, nil
}

// Value returns the JSON-able value of a node: map[string]any, []any, string,
// int, bool, float64 or nil. Alias nodes are leaves and return nil; the walker
// never follows one, so a cyclic anchor cannot cause a stack overflow.
func Value(n *yaml.Node) any {
	if n == nil {
		return nil
	}
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) > 0 {
			return Value(n.Content[0])
		}
		return nil
	case yaml.ScalarNode:
		return scalarValue(n)
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			out = append(out, Value(c))
		}
		return out
	case yaml.MappingNode:
		m := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			m[n.Content[i].Value] = Value(n.Content[i+1])
		}
		return m
	case yaml.AliasNode:
		return nil // leaf: never follow an alias
	default:
		return nil
	}
}

func scalarValue(n *yaml.Node) any {
	switch n.Tag {
	case "!!bool":
		return n.Value == "true" || n.Value == "True" || n.Value == "TRUE" || n.Value == "yes"
	case "!!int":
		if i, err := strconv.ParseInt(n.Value, 0, 64); err == nil {
			return int(i)
		}
		return n.Value
	case "!!float":
		if f, err := strconv.ParseFloat(n.Value, 64); err == nil {
			return f
		}
		return n.Value
	case "!!null":
		return nil
	default:
		return n.Value
	}
}

// rootMapping returns the top mapping of a document node, or nil.
func rootMapping(root *yaml.Node) *yaml.Node {
	if root == nil {
		return nil
	}
	if root.Kind == yaml.DocumentNode {
		if len(root.Content) == 0 {
			return nil
		}
		root = root.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil
	}
	return root
}

// scalarNode builds a plain string scalar node.
func scalarNode(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

// commentize turns note text into a yaml head comment (each line prefixed).
// The emitter also prefixes a "#", so both forms round-trip; we prefix here so
// the stored node reads like a comment.
func commentize(note string) string {
	if note == "" {
		return ""
	}
	lines := strings.Split(note, "\n")
	for i, l := range lines {
		if l == "" {
			lines[i] = "#"
		} else {
			lines[i] = "# " + l
		}
	}
	return strings.Join(lines, "\n")
}

// decommentize strips the leading "#" and one optional space from each line of
// a stored comment.
func decommentize(c string) string {
	if c == "" {
		return ""
	}
	lines := strings.Split(c, "\n")
	for i, l := range lines {
		l = strings.TrimPrefix(l, "#")
		l = strings.TrimPrefix(l, " ")
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}
