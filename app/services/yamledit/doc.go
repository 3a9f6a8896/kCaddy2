// Package yamledit edits one object inside a whole kcaddy.yaml scenario by
// surgery on the parsed yaml.Node tree, then re-emits the tree. A scenario is a
// complete file: editing one object through a form must not destroy the other
// objects, their comments, or their key order. Re-emitting from a
// caddyconfig.Document is not possible (its types carry no usable yaml tags and
// hold any unions), and a string builder loses everything the form does not
// model; this package keeps the tree and mutates it in place.
//
// Sections, YAML paths and kinds come from caddyconfig.Catalog(); references
// come from caddyconfig.References. This package never reads or writes files,
// never takes locks, and never calls Lint — the store does that.
//
// # What is lost on the first write
//
// The first Emit re-serialises the whole tree, so a few things the parser does
// not model on the node tree are lost, by design:
//
//   - blank lines (yaml.Node has no representation for them);
//   - the file-wide original indentation (Emit always writes a two-space indent);
//   - the leading "---" document marker;
//   - comments that sat inside a list value that was replaced because it changed;
//   - comments attached to a key that was deleted.
//
// Comments on untouched keys, head comments on objects, and inline comments on
// keys that stay are preserved. A changed scalar keeps its key node and that
// key's comments; only the value node is swapped.
//
// # Aliases
//
// Alias nodes are leaves for every walker here. No function follows an Alias, so
// a cyclic anchor such as `a: &x [*x]` is safe for Parse, List, Names, Value and
// Emit.
package yamledit

import (
	"errors"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"gopkg.in/yaml.v3"
)

// Sentinel errors returned by the package.
var (
	// ErrNotFound is returned when the located object does not exist.
	ErrNotFound = errors.New("yamledit: object not found")
	// ErrExists is returned when an insert or rename would collide with an
	// existing name.
	ErrExists = errors.New("yamledit: object already exists")
	// ErrAmbiguous is returned when a sites entry's sitename is duplicated.
	ErrAmbiguous = errors.New("yamledit: name is ambiguous")
	// ErrNotMapping is returned when the document is not a single mapping.
	ErrNotMapping = errors.New("yamledit: document must be a single mapping")
)

// Locator addresses one object inside a document. Name is "default" for
// singleton sections (document, paths, coraza, ...).
type Locator struct{ Section, Name string }

// Entry is one object found in a section.
type Entry struct {
	Name  string
	Key   *yaml.Node // map key node; nil for list items and the document
	Value *yaml.Node
	Index int // position in sites; -1 otherwise
}

// PatchResult reports the paths of scalars whose emit style changed on the
// first write. Callers surface them as a style_changed warning.
type PatchResult struct{ StyleChanged []string }

// RenameResult reports how many references were rewritten and which could not
// be rewritten safely (glob, raw text, and non-single-value at-name uses).
type RenameResult struct {
	Rewritten   int
	Unrewritten []caddyconfig.Ref
}
