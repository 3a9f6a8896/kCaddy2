package scaffold_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/framework"
	"github.com/3a9f6a8896/kcaddy2/app/services/scaffold"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// minimalManifest is enough for Plan/Apply without reading SrcDir manifest.
func minimalManifest() *framework.Manifest {
	return &framework.Manifest{
		Editions: framework.EditionsConfig{
			Active:    "standard",
			Available: []string{"public", "standard", "enterprise"},
		},
		Modules: map[string]framework.ModuleSpec{
			"serve": {Scaffold: true, Runtime: true, Editions: []string{"public", "standard", "enterprise"}},
		},
	}
}

// writeFixture builds a tiny source tree with meta-layer + secrets for golden tests.
func writeFixture(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		"go.mod":                               "module example.com/demo\n\ngo 1.26\n",
		"README.md":                            "# Source README with ai-os refs\n",
		"AGENTS.md":                            "# Source AGENTS — do not ship\n",
		"app/hello.go":                         "package app\n",
		"app/services/framework/manifest.yaml": "editions:\n  active: standard\n  available: [public, standard, enterprise]\nmodules: {}\n",
		"ai-os/tools/aios.py":                  "# meta\n",
		"project/memory/decisions/D001.md":     "# secret memory\n",
		"project/session/handover.md":          "# session cruft\n",
		"project/stories/active/S-001.md":      "# story\n",
		".env":                                 "SECRET=do-not-copy\n",
		".env.local":                           "SECRET=local\n",
		"secrets/api.key":                      "key-material\n",
		"keys/id_rsa":                          "-----BEGIN " + "PRIVATE KEY-----\n",
		"certs/server.pem":                     "-----BEGIN CERTIFICATE-----\n",
	}
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	}
}

func TestStandaloneGolden_NoMetaSecretsEnv(t *testing.T) {
	src := t.TempDir()
	writeFixture(t, src)
	out := t.TempDir()

	cfg := scaffold.Config{
		SrcDir:     src,
		OutDir:     out,
		Edition:    "standard",
		Apply:      true,
		Standalone: true,
	}
	plan, err := scaffold.Apply(cfg, minimalManifest())
	require.NoError(t, err)
	require.NotEmpty(t, plan)

	// Golden: no internal tooling dirs, no memory files, no .env in output.
	var found []string
	err = filepath.WalkDir(out, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, _ := filepath.Rel(out, path)
		rel = filepath.ToSlash(rel)
		found = append(found, rel)
		assert.False(t, rel == "ai-os" || strings.HasPrefix(rel, "ai-os/"), "must not contain ai-os: %s", rel)
		assert.False(t, strings.Contains(rel, "memory"), "must not contain memory path: %s", rel)
		assert.False(t, strings.Contains(filepath.Base(rel), ".env"), "must not contain .env: %s", rel)
		assert.False(t, rel == "secrets" || strings.HasPrefix(rel, "secrets/"), "must not contain secrets: %s", rel)
		assert.False(t, strings.HasSuffix(rel, "id_rsa") || strings.HasSuffix(rel, ".pem"), "must not contain private key material: %s", rel)
		return nil
	})
	require.NoError(t, err)

	assert.FileExists(t, filepath.Join(out, "app", "hello.go"))
	readme, err := os.ReadFile(filepath.Join(out, "README.md"))
	require.NoError(t, err)
	assert.Contains(t, string(readme), "Not production-ready")
	assert.Contains(t, string(readme), "security source of truth")
	assert.NotContains(t, strings.ToLower(string(readme)), "is production-ready")

	agents, err := os.ReadFile(filepath.Join(out, "AGENTS.md"))
	require.NoError(t, err)
	assert.Contains(t, string(agents), "Not production-ready")
	assert.Contains(t, string(agents), "Security SoT was stripped")
	assert.NotContains(t, strings.ToLower(string(agents)), "is production-ready")
}

func TestStandalonePlan_DeniesAbsolutePaths(t *testing.T) {
	src := t.TempDir()
	writeFixture(t, src)

	cfg := scaffold.Config{
		SrcDir:     src,
		OutDir:     t.TempDir(),
		Edition:    "standard",
		Standalone: true,
	}
	plan, err := scaffold.Plan(cfg, minimalManifest())
	require.NoError(t, err)

	for _, e := range plan {
		if e.Action == scaffold.ActionCopy {
			assert.False(t, scaffold.IsAbsoluteDeny(e.Rel),
				"absolute-deny path must not be ActionCopy: %s", e.Rel)
		}
		for _, prefix := range []string{"ai-os", "project", "secrets"} {
			if e.Rel == prefix || strings.HasPrefix(e.Rel, prefix+"/") {
				assert.Equal(t, scaffold.ActionDeny, e.Action,
					"%s must be deny, got %s", e.Rel, e.Action)
			}
		}
		if strings.Contains(filepath.Base(e.Rel), ".env") {
			assert.Equal(t, scaffold.ActionDeny, e.Action)
		}
	}
}

func TestIsAbsoluteDeny(t *testing.T) {
	cases := []struct {
		rel  string
		want bool
	}{
		{"secrets/x", true},
		{"project/memory/D001.md", true},
		{"project/session/h.md", true},
		{".env", true},
		{".env.local", true},
		{"config/.env.prod", true},
		{"keys/id_rsa", true},
		{"tls/server.pem", true},
		{"app/hello.go", false},
		{"README.md", false},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, scaffold.IsAbsoluteDeny(tc.rel), tc.rel)
	}
}

func TestAbsoluteDenyFailClosed_CopyRejected(t *testing.T) {
	// White-box via Apply on a tree where we temporarily rely on AbsoluteDeny
	// catching .env — Plan must not ActionCopy it; assert helper rejects copies.
	src := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, ".env"), []byte("x=1\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(src, "app", "services", "framework"), 0o755))
	require.NoError(t, os.WriteFile(
		filepath.Join(src, "app", "services", "framework", "manifest.yaml"),
		[]byte("editions:\n  active: standard\n  available: [standard]\nmodules: {}\n"),
		0o644,
	))
	require.NoError(t, os.WriteFile(filepath.Join(src, "app", "x.go"), []byte("package app\n"), 0o644))

	plan, err := scaffold.Plan(scaffold.Config{
		SrcDir:  src,
		OutDir:  t.TempDir(),
		Edition: "standard",
	}, minimalManifest())
	require.NoError(t, err)

	for _, e := range plan {
		if e.Rel == ".env" {
			assert.Equal(t, scaffold.ActionDeny, e.Action)
		}
		assert.False(t, e.Action == scaffold.ActionCopy && scaffold.IsAbsoluteDeny(e.Rel))
	}
}
