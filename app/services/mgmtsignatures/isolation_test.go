package mgmtsignatures_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPackageDoesNotImportInterfaces(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		require.NoError(t, err)
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			assert.NotContains(t, p, "github.com/3a9f6a8896/kcaddy2/app/interfaces", path)
		}
	}
}

func TestPackageDoesNotWriteHelpersFilters(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		text := string(raw)
		assert.NotContains(t, text, "helpers.filters", path)
		assert.NotContains(t, text, "pathLooksUnsafe", path)
		assert.NotContains(t, text, "inet <<=", path)
		assert.NotContains(t, text, `"net/http"`, path)
	}
}

func TestLoaderDoesNotPatchVerdict(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("loader.go")
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "PatchSignatureLabels")
	assert.NotContains(t, string(raw), "verdict =")
}
