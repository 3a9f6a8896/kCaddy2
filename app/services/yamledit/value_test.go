package yamledit

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCyclicAnchor proves no walker follows an alias: a self-referential anchor
// must not overflow the stack.
func TestCyclicAnchor(t *testing.T) {
	root, err := Parse([]byte("a: &x [*x]\n"))
	require.NoError(t, err)

	assert.NotPanics(t, func() {
		_, _ = List(root, "document")
		_ = Names(root)
		_ = Value(rootMapping(root))
		_, _ = Emit(root)
	})
}

func TestValue_types(t *testing.T) {
	root := mustParse(t, "a: 1\nb: true\nc: 1.5\nd: text\ne: null\nf: [1, 2]\ng: {x: y}\n")
	m, ok := Value(rootMapping(root)).(map[string]any)
	require.True(t, ok)
	assert.Equal(t, 1, m["a"])
	assert.Equal(t, true, m["b"])
	assert.Equal(t, 1.5, m["c"])
	assert.Equal(t, "text", m["d"])
	assert.Nil(t, m["e"])
	assert.Equal(t, []any{1, 2}, m["f"])
	assert.Equal(t, map[string]any{"x": "y"}, m["g"])
}

// TestValue_edgeMarshalsJSON checks Value on every object of the edge fixture is
// JSON-able.
func TestValue_edgeMarshalsJSON(t *testing.T) {
	data, err := os.ReadFile("../../../testing/e2e/edge/fixtures/generated/kcaddy.edge.yaml")
	require.NoError(t, err)
	root, err := Parse(data)
	require.NoError(t, err)

	for _, sec := range caddyconfig.Catalog() {
		entries, err := List(root, sec.ID)
		require.NoError(t, err)
		for _, e := range entries {
			_, err := json.Marshal(Value(e.Value))
			require.NoError(t, err, "section %s object %q must marshal to JSON", sec.ID, e.Name)
		}
	}
}
