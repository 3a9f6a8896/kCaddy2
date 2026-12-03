package scaffold_test

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/scaffold"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repoRoot finds the repo root by walking up from the test file location.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../../..")
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(dir, "go.mod"))
	require.NoError(t, err, "expected go.mod at repo root %s", dir)
	return dir
}

// TestDryRunNoProtectedPaths verifies that the plan for the public edition
// never lists .git, internal tooling dirs, project, examples, or sandbox as an action other than "deny".
func TestDryRunNoProtectedPaths(t *testing.T) {
	cfg := scaffold.Config{
		SrcDir:  repoRoot(t),
		OutDir:  t.TempDir(),
		Edition: "public",
	}
	plan, err := scaffold.Plan(cfg, nil)
	require.NoError(t, err)

	for _, entry := range plan {
		if entry.Action == scaffold.ActionDeny {
			continue
		}
		for _, deny := range scaffold.DenyPaths {
			assert.False(t,
				entry.Rel == deny || strings.HasPrefix(entry.Rel, deny+"/"),
				"protected path %q must not appear as %s", entry.Rel, entry.Action,
			)
		}
	}
}

// TestPublicEditionExcludesAuthAdmin verifies the plan excludes the expected
// directories when auth and admin are not in the public edition.
func TestPublicEditionExcludesAuthAdmin(t *testing.T) {
	cfg := scaffold.Config{
		SrcDir:  repoRoot(t),
		OutDir:  t.TempDir(),
		Edition: "public",
	}
	plan, err := scaffold.Plan(cfg, nil)
	require.NoError(t, err)

	// None of these should appear as "copy" actions in a public plan.
	mustExclude := []string{
		"app/services/auth/",
		"app/services/admin/",
		"app/services/profile/",
		"app/core/",
	}
	for _, entry := range plan {
		if entry.Action != scaffold.ActionCopy {
			continue
		}
		for _, prefix := range mustExclude {
			assert.False(t,
				strings.HasPrefix(entry.Rel, prefix),
				"public plan should not copy %q (excluded module dir)", entry.Rel,
			)
		}
	}
}

// TestEditionOverrideFilesPresent verifies that every file listed in EditionOverride
// for the public edition has a corresponding embedded template.
func TestEditionOverrideFilesPresent(t *testing.T) {
	overrides := scaffold.EditionOverride["public"]
	require.NotEmpty(t, overrides, "public edition should have overrides")

	for dest, tmplSrc := range overrides {
		data, err := scaffold.ReadEmbeddedTemplate(tmplSrc)
		require.NoError(t, err, "embedded template for %q (src=%s) missing", dest, tmplSrc)
		assert.NotEmpty(t, data)
	}
}

// TestEmbeddedTemplatesParseAsGo verifies all embedded .go.tmpl files are
// syntactically valid Go source.
func TestEmbeddedTemplatesParseAsGo(t *testing.T) {
	paths, err := scaffold.EmbeddedTemplates()
	require.NoError(t, err)
	require.NotEmpty(t, paths, "expected at least one embedded template")

	fset := token.NewFileSet()
	for _, path := range paths {
		data, err := scaffold.ReadEmbeddedTemplate(path)
		require.NoError(t, err)
		_, err = parser.ParseFile(fset, path, data, parser.AllErrors)
		assert.NoError(t, err, "template %s must be syntactically valid Go", path)
	}
}

// TestPublicEditionBuilds scaffolds a public edition to a temp dir and verifies
// that go build ./... passes on the output tree.
func TestPublicEditionBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping scaffold build test in short mode")
	}
	outDir := t.TempDir()
	cfg := scaffold.Config{
		SrcDir:  repoRoot(t),
		OutDir:  outDir,
		Edition: "public",
		Apply:   true,
	}
	plan, err := scaffold.Apply(cfg, nil)
	require.NoError(t, err, "scaffold apply failed")
	require.NotEmpty(t, plan)

	// go build ./app/services/... to avoid building the whole workspace
	// (examples/reference is a separate module in go.work).
	cmd := exec.Command("go", "build", "./app/...", "./cmd/...")
	cmd.Dir = outDir
	out, err := cmd.CombinedOutput()
	assert.NoError(t, err, "go build in public scaffold output failed:\n%s", out)
}
