package local

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestResolveSocketPath_RequiresXDGRuntimeDir(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")

	_, err := ResolveSocketPath()
	require.Error(t, err)
	require.Contains(t, err.Error(), "XDG_RUNTIME_DIR")
}

func TestResolveSocketPath_JoinsRuntimeDirKcaddySocketName(t *testing.T) {
	runtimeDir, err := os.MkdirTemp(".", "kcaddy-uds-resolve-*")
	require.NoError(t, err)
	defer os.RemoveAll(runtimeDir)

	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	path, err := ResolveSocketPath()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(runtimeDir, "kcaddy", SocketName), path)
}

func TestEnsureSocketDir_CreatesPrivateDir(t *testing.T) {
	// Thin wrapper smoke: full refuse-/tmp and world-writable coverage lives
	// in app/platform/uds.
	runtimeDir, err := os.MkdirTemp(".", "kcaddy-uds-runtimedir-*")
	require.NoError(t, err)
	defer os.RemoveAll(runtimeDir)

	dir, err := EnsureSocketDir(runtimeDir)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(runtimeDir, "kcaddy"), dir)

	info, err := os.Stat(dir)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(SocketDirMode), info.Mode().Perm())
}

func TestListen_SetsSocketMode0600(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), SocketName)

	ln, err := Listen(sockPath)
	require.NoError(t, err)
	defer ln.Close()

	info, err := os.Stat(sockPath)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(SocketMode), info.Mode().Perm())
}

func TestServer_ServeOverUDS_RoutesReachable(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), SocketName)

	srv := NewServer(nil)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, sockPath, true) }()

	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sockPath)
			},
		},
	}

	waitForSocket(t, sockPath)

	for _, path := range []string{"/local/v1/health", "/local/v1/version", "/local/v1/status"} {
		resp, err := client.Get("http://local" + path)
		require.NoError(t, err, "GET %s", path)
		require.Equal(t, http.StatusOK, resp.StatusCode, "GET %s", path)
		resp.Body.Close()
	}

	cancel()
	require.NoError(t, <-done)
}

func waitForSocket(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("socket %q was never created", path)
}
