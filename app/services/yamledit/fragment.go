package yamledit

import (
	"bytes"
	"errors"
	"io"

	"gopkg.in/yaml.v3"
)

// Fragment emits a bare value node as its own document, with note as the head
// comment. The caller's node is not modified.
func Fragment(value *yaml.Node, note string) ([]byte, error) {
	v := copyNode(value)
	if v == nil {
		v = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	}
	v.HeadComment = commentize(note)
	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{v}}
	return Emit(doc)
}

// ParseFragment reads a fragment written by Fragment: the bare value node and
// its note (head comment without the "# " prefix). The root need not be a
// mapping.
func ParseFragment(data []byte) (value *yaml.Node, note string, err error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var root yaml.Node
	if err := dec.Decode(&root); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, "", ErrNotMapping
		}
		return nil, "", err
	}
	v := &root
	if root.Kind == yaml.DocumentNode {
		if len(root.Content) == 0 {
			return nil, "", ErrNotMapping
		}
		v = root.Content[0]
	}
	note = decommentize(v.HeadComment)
	v.HeadComment = ""
	// A document-level head comment on a block collection can re-attach to the
	// first child on decode; recover it there so the note round-trips.
	if note == "" && (v.Kind == yaml.MappingNode || v.Kind == yaml.SequenceNode) && len(v.Content) > 0 {
		note = decommentize(v.Content[0].HeadComment)
		v.Content[0].HeadComment = ""
	}
	return v, note, nil
}

// copyNode returns a deep copy of a node tree (aliases copied as leaves).
func copyNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	c := *n
	if len(n.Content) > 0 {
		c.Content = make([]*yaml.Node, len(n.Content))
		for i, child := range n.Content {
			c.Content[i] = copyNode(child)
		}
	}
	// Alias points into the original tree; keep the pointer (leaf, not followed).
	return &c
}
