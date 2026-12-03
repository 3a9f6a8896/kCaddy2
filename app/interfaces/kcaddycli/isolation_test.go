package kcaddycli_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestLeavesDoNotImportAssembler mirrors the depguard rule leaves-no-assembler
// so the boundary is also enforced by `go test` where golangci-lint is absent.
func TestLeavesDoNotImportAssembler(t *testing.T) {
	const banned = "github.com/3a9f6a8896/kcaddy2/app/interfaces/kcaddycli"
	for _, leaf := range []string{"cli", "agentcli", "caddydcli", "clientcli", "compilercli"} {
		dir := filepath.Join("..", leaf)
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, perr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if perr != nil {
				return nil // build-tagged probe files etc.
			}
			for _, imp := range f.Imports {
				require.NotEqual(t, `"`+banned+`"`, imp.Path.Value, "%s imports the assembler", path)
			}
			return nil
		})
		require.NoError(t, err)
	}
}
