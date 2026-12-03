package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveHome_env(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KCADDY_HOME", dir)
	h, err := ResolveHome()
	require.NoError(t, err)
	assert.Equal(t, dir, h)

	t.Setenv("KCADDY_HOME", "relative")
	_, err = ResolveHome()
	require.Error(t, err)
	t.Setenv("KCADDY_HOME", filepath.Join(dir, "missing"))
	_, err = ResolveHome()
	require.Error(t, err)
}

func TestHomeFromExecutable(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "bin"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "config"), 0o755))
	exe := filepath.Join(root, "bin", "kcaddy")
	require.NoError(t, os.WriteFile(exe, nil, 0o755))
	link := filepath.Join(t.TempDir(), "kcaddy")
	require.NoError(t, os.Symlink(exe, link))

	real, _ := filepath.EvalSymlinks(root)
	assert.Equal(t, real, homeFromExecutable(exe))
	assert.Equal(t, real, homeFromExecutable(link))

	other := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(other, "bin"), 0o755))
	nb := filepath.Join(other, "bin", "kcaddy")
	require.NoError(t, os.WriteFile(nb, nil, 0o755))
	assert.Empty(t, homeFromExecutable(nb), "no sibling config/")
	assert.Empty(t, homeFromExecutable(filepath.Join(root, "config", "x")))
}

func TestInitHome_defaultsAndDotenv(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(home, "config"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(home, "config", ".env"), []byte("KCADDY_ROOT=/explicit\n"), 0o600))
	t.Setenv("KCADDY_HOME", home)
	for _, k := range []string{"KCADDY_ROOT", "KCADDY_AGENT_DB_PATH", "KCADDY_OPS_DB_PATH"} {
		t.Setenv(k, "")
		require.NoError(t, os.Unsetenv(k))
	}
	require.NoError(t, InitHome(nil))
	assert.Equal(t, "/explicit", os.Getenv("KCADDY_ROOT"))
	assert.Equal(t, filepath.Join(home, "data", "agent.db"), os.Getenv("KCADDY_AGENT_DB_PATH"))
	assert.Equal(t, filepath.Join(home, "data", "caddyops.sqlite"), os.Getenv("KCADDY_OPS_DB_PATH"))
}

func TestResolvePath_homeConfig(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(home, "config"), 0o755))
	p := filepath.Join(home, "config", "kcaddy.yaml")
	require.NoError(t, os.WriteFile(p, []byte("x: 1\n"), 0o600))
	t.Setenv("KCADDY_HOME", home)
	t.Chdir(t.TempDir())
	got, gen, err := resolvePath("")
	require.NoError(t, err)
	assert.False(t, gen)
	assert.Equal(t, p, got)
}
