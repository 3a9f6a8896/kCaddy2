package mgmtfiles_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtfiles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testLayout(t *testing.T) (base, configDir, logDir, redirectorPath string) {
	base = t.TempDir()
	configDir = filepath.Join(base, "config")
	logDir = filepath.Join(base, "logs")
	require.NoError(t, os.MkdirAll(configDir, 0o755))
	require.NoError(t, os.MkdirAll(logDir, 0o755))
	redirectorPath = filepath.Join(configDir, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(redirectorPath, []byte("sites: []\n"), 0o644))
	return base, configDir, logDir, redirectorPath
}

func newTestService(t *testing.T, base, redirectorPath string) *mgmtfiles.Service {
	doc := &caddyconfig.Document{
		Paths: &caddyconfig.PathsConfig{Root: base, ConfigDir: "config", Log: "logs"},
	}
	reg, err := mgmtfiles.NewRootRegistry(redirectorPath, doc)
	require.NoError(t, err)
	return mgmtfiles.NewService(reg)
}

func TestValidateRelPath_RejectsTraversal(t *testing.T) {
	t.Parallel()
	cases := []string{
		"../secret",
		"foo/../bar",
		"/absolute",
		"foo\\bar",
		"%2e",
		"%2E",
		"%2e%2e",
	}
	for _, path := range cases {
		err := mgmtfiles.ValidateRelPath(path)
		assert.Error(t, err, path)
		assert.ErrorIs(t, err, mgmtfiles.ErrBadPath, path)
	}
}

func TestPathGuard_ProtectedFlags(t *testing.T) {
	t.Parallel()
	g := mgmtfiles.NewPathGuard("config/kcaddy.yaml")
	assert.True(t, g.IsProtected(contract.Config, ""))
	assert.True(t, g.IsProtected(contract.Config, "config/kcaddy.yaml"))
	assert.True(t, g.IsProtected(contract.Config, "kcaddy.yaml"))
	assert.True(t, g.IsProtected(contract.Config, "Caddyfile"))
	assert.True(t, g.IsProtected(contract.Config, "helpers/extra.conf"))
	assert.True(t, g.IsProtected(contract.Config, "sites-enabled/site.yaml"))
	assert.True(t, g.IsProtected(contract.Config, "logs/global-logger/audit.jsonl"))
	assert.True(t, g.IsProtected(contract.Config, "global-logger/audit.jsonl"))
	assert.True(t, g.IsProtected(contract.Config, ".kcaddy_build_tmp"))
	assert.True(t, g.IsProtected(contract.Config, "nested/kcaddy/child"))
	assert.False(t, g.IsProtected(contract.Config, "config/notes.txt"))
	assert.True(t, g.IsWriteForbidden(contract.Config, "logs/global-logger/hit.jsonl"))
	assert.False(t, g.IsWriteForbidden(contract.Config, "config/kcaddy.yaml"))
}

func TestService_ListAndReadHappyPath(t *testing.T) {
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "notes.txt"), []byte("hello"), 0o644))
	svc := newTestService(t, base, redirectorPath)

	list, err := svc.List(contract.Config, "", "")
	require.NoError(t, err)
	require.NotNil(t, list)
	assert.Equal(t, contract.Config, list.Root)
	assert.NotEmpty(t, list.Data)

	content, err := svc.Read(contract.Config, "config/notes.txt")
	require.NoError(t, err)
	assert.Equal(t, "hello", content.Content)
	assert.Equal(t, contract.Utf8, content.Encoding)
}

func TestService_ReadRejectsOversize(t *testing.T) {
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	big := make([]byte, mgmtfiles.MaxContentBytes+1)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "big.bin"), big, 0o644))
	svc := newTestService(t, base, redirectorPath)

	_, err := svc.Read(contract.Config, "config/big.bin")
	require.Error(t, err)
	assert.ErrorIs(t, err, mgmtfiles.ErrPayloadTooLarge)
}

func TestService_ReadAtSizeBoundary(t *testing.T) {
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	exact := make([]byte, mgmtfiles.MaxContentBytes)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "exact.bin"), exact, 0o644))
	svc := newTestService(t, base, redirectorPath)

	content, err := svc.Read(contract.Config, "config/exact.bin")
	require.NoError(t, err)
	assert.Equal(t, int64(mgmtfiles.MaxContentBytes), content.Size)
}

func TestService_ListSymlinkInPathForbidden(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink perms differ on windows")
	}
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	target := filepath.Join(configDir, "real.txt")
	require.NoError(t, os.WriteFile(target, []byte("x"), 0o644))
	require.NoError(t, os.Symlink(target, filepath.Join(configDir, "link")))
	svc := newTestService(t, base, redirectorPath)

	_, err := svc.Read(contract.Config, "config/link")
	require.Error(t, err)
	assert.ErrorIs(t, err, mgmtfiles.ErrForbidden)

	_, err = svc.List(contract.Config, "config/link", "")
	require.Error(t, err)
	assert.ErrorIs(t, err, mgmtfiles.ErrForbidden)
}

func TestService_RootsUnavailable(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "missing-runtime-root")
	doc := &caddyconfig.Document{
		Paths: &caddyconfig.PathsConfig{Root: missing},
	}
	reg, err := mgmtfiles.NewRootRegistry(filepath.Join(missing, "config/kcaddy.yaml"), doc)
	require.NoError(t, err)
	svc := mgmtfiles.NewService(reg)

	_, err = svc.List(contract.Config, "", "")
	require.Error(t, err)
	assert.ErrorIs(t, err, mgmtfiles.ErrRootsUnavailable)
}

func TestService_ListTruncationCap(t *testing.T) {
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	for i := range mgmtfiles.MaxListEntries + 5 {
		name := filepath.Join(configDir, fmt.Sprintf("file_%05d.txt", i))
		require.NoError(t, os.WriteFile(name, []byte("x"), 0o644))
	}
	svc := newTestService(t, base, redirectorPath)

	list, err := svc.List(contract.Config, "config", "")
	require.NoError(t, err)
	require.NotNil(t, list.Truncated)
	assert.True(t, *list.Truncated)
	assert.LessOrEqual(t, len(list.Data), mgmtfiles.MaxListEntries)
}

func TestRootRegistry_SingleRuntimeRoot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	configDir := filepath.Join(base, "config")
	logDir := filepath.Join(base, "logs")
	require.NoError(t, os.MkdirAll(configDir, 0o755))
	require.NoError(t, os.MkdirAll(logDir, 0o755))
	redirector := filepath.Join(configDir, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(redirector, []byte("sites: []\n"), 0o644))

	doc := &caddyconfig.Document{
		Paths: &caddyconfig.PathsConfig{
			Root:      base,
			ConfigDir: "config",
			Log:       "logs",
		},
	}
	reg, err := mgmtfiles.NewRootRegistry(redirector, doc)
	require.NoError(t, err)
	roots := reg.ListRoots()
	require.Len(t, roots, 1)
	assert.Equal(t, contract.Config, roots[0].Id)
	assert.True(t, roots[0].Available)

	listSvc := mgmtfiles.NewService(reg)
	list, err := listSvc.List(contract.Config, "", "")
	require.NoError(t, err)
	names := make([]string, 0, len(list.Data))
	for _, e := range list.Data {
		names = append(names, e.Name)
	}
	assert.Contains(t, names, "config")
	assert.Contains(t, names, "logs")
}

func TestService_ListFilterQuery(t *testing.T) {
	t.Parallel()
	base, configDir, _, redirectorPath := testLayout(t)
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "alpha.txt"), []byte("a"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "beta.txt"), []byte("b"), 0o644))
	svc := newTestService(t, base, redirectorPath)

	list, err := svc.List(contract.Config, "config", "alpha")
	require.NoError(t, err)
	assert.Len(t, list.Data, 1)
	assert.Equal(t, "alpha.txt", list.Data[0].Name)
	assert.Equal(t, "config/alpha.txt", list.Data[0].Path)
}
