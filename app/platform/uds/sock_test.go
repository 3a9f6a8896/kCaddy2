package uds

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const testSocketName = "agent.sock"

func TestResolvePath_RequiresXDGRuntimeDir(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")

	_, err := ResolvePath(testSocketName)
	require.Error(t, err)
	require.Contains(t, err.Error(), "XDG_RUNTIME_DIR")
}

func TestEnsureSocketDir_RefusesTmp(t *testing.T) {
	cases := []string{"/tmp", "/tmp/foo", "/tmp/foo/bar"}
	for _, dir := range cases {
		_, err := EnsureSocketDir(dir)
		require.Error(t, err, "expected refusal for %q", dir)
		require.Contains(t, err.Error(), "/tmp")
	}
}

func TestEnsureSocketDir_RefusesWorldWritableParent(t *testing.T) {
	// A non-/tmp runtime dir, deliberately world-writable.
	runtimeDir, err := os.MkdirTemp(".", "kcaddy-uds-worldwritable-*")
	require.NoError(t, err)
	defer os.RemoveAll(runtimeDir)
	require.NoError(t, os.Chmod(runtimeDir, 0o777))

	_, err = EnsureSocketDir(runtimeDir)
	require.Error(t, err)
	require.Contains(t, err.Error(), "world-writable")
}

func TestEnsureSocketDir_RefusesMissingRuntimeDir(t *testing.T) {
	_, err := EnsureSocketDir(filepath.Join(".", "kcaddy-uds-does-not-exist"))
	require.Error(t, err)
}

func TestEnsureSocketDir_CreatesPrivateDir(t *testing.T) {
	runtimeDir, err := os.MkdirTemp(".", "kcaddy-uds-runtimedir-*")
	require.NoError(t, err)
	defer os.RemoveAll(runtimeDir)

	dir, err := EnsureSocketDir(runtimeDir)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(runtimeDir, "kcaddy"), dir)

	info, err := os.Stat(dir)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(SocketDirMode), info.Mode().Perm())

	// Repairs mode of a pre-existing, over-permissive directory.
	require.NoError(t, os.Chmod(dir, 0o777))
	dir2, err := EnsureSocketDir(runtimeDir)
	require.NoError(t, err)
	require.Equal(t, dir, dir2)
	info2, err := os.Stat(dir2)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(SocketDirMode), info2.Mode().Perm())
}

func TestResolvePath_JoinsRuntimeDirKcaddySocketName(t *testing.T) {
	runtimeDir, err := os.MkdirTemp(".", "kcaddy-uds-resolve-*")
	require.NoError(t, err)
	defer os.RemoveAll(runtimeDir)

	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	path, err := ResolvePath(testSocketName)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(runtimeDir, "kcaddy", testSocketName), path)
}

func TestListen_SetsSocketMode0600(t *testing.T) {
	// Listen() itself enforces only bind/unlink/mode policy, not the
	// /tmp path-policy layer (that's EnsureSocketDir/ResolvePath),
	// so a short t.TempDir() path is fine here and keeps the socket path
	// under the platform AF_UNIX length limit.
	sockPath := filepath.Join(t.TempDir(), testSocketName)

	ln, err := Listen(sockPath)
	require.NoError(t, err)
	defer ln.Close()

	info, err := os.Stat(sockPath)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(SocketMode), info.Mode().Perm())
}

func TestListen_UnlinksStaleSocketFile(t *testing.T) {
	dir := t.TempDir()
	sockPath := filepath.Join(dir, testSocketName)

	// Simulate a leftover socket file from a crashed daemon: a plain file
	// (not an actual bound socket) sitting at the target path.
	require.NoError(t, os.WriteFile(sockPath, []byte("stale"), 0o600))

	ln, err := Listen(sockPath)
	require.NoError(t, err)
	defer ln.Close()
}

func TestListen_RefusesWhenUnlinkFailsAndLive(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("unlink-permission simulation requires a non-root process")
	}

	dir := t.TempDir()
	sockPath := filepath.Join(dir, testSocketName)

	ln1, err := Listen(sockPath)
	require.NoError(t, err)
	defer ln1.Close()

	// Keep ln1 alive and accepting so the liveness dial probe succeeds.
	go func() {
		for {
			c, err := ln1.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	// Revoke write permission on the containing directory so a second
	// unlink attempt fails, while ln1 keeps the socket live.
	require.NoError(t, os.Chmod(dir, 0o500))
	defer os.Chmod(dir, 0o700) //nolint:errcheck // best-effort restore for TempDir cleanup

	_, err = Listen(sockPath)
	require.Error(t, err)
	require.Contains(t, err.Error(), "refusing to start")
}

func TestListen_RefusesWhenUnlinkFailsAndNotLive(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("unlink-permission simulation requires a non-root process")
	}

	dir := t.TempDir()
	sockPath := filepath.Join(dir, testSocketName)
	require.NoError(t, os.WriteFile(sockPath, []byte("stale"), 0o600))

	require.NoError(t, os.Chmod(dir, 0o500))
	defer os.Chmod(dir, 0o700) //nolint:errcheck // best-effort restore for TempDir cleanup

	_, err := Listen(sockPath)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unlink stale socket")
}

func TestWrapPeerCred_AcceptsSameUID(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), testSocketName)

	ln, err := Listen(sockPath)
	require.NoError(t, err)
	defer ln.Close()

	guarded := WrapPeerCred(ln, nil)

	done := make(chan error, 1)
	go func() {
		c, err := net.Dial("unix", sockPath)
		if err != nil {
			done <- err
			return
		}
		_ = c.Close()
		done <- nil
	}()

	conn, err := guarded.Accept()
	require.NoError(t, err)
	_ = conn.Close()
	require.NoError(t, <-done)
}
