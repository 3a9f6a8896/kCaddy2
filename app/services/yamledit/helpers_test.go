package yamledit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// goldenCompare compares got against testdata/<name>. Set YAMLEDIT_UPDATE=1 to
// (re)write the golden file instead of comparing.
func goldenCompare(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("YAMLEDIT_UPDATE") != "" {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, got, 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "missing golden %s (run with YAMLEDIT_UPDATE=1)", path)
	require.Equal(t, string(want), string(got), "golden mismatch for %s", name)
}

// mustParse parses or fails the test.
func mustParse(t *testing.T, src string) *yaml.Node {
	t.Helper()
	root, err := Parse([]byte(src))
	require.NoError(t, err)
	return root
}

// refsOf decodes src and returns its references resolved against root, which
// must be the tree the positions should resolve against.
func refsOf(t *testing.T, src string, root *yaml.Node) []caddyconfig.Ref {
	t.Helper()
	doc, _ := caddyconfig.Decode([]byte(src))
	require.NotNil(t, doc)
	return caddyconfig.References(doc, root)
}
