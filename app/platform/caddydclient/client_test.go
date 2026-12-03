package caddydclient

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func startFakeCaddyd(t *testing.T, handler http.Handler) *Client {
	t.Helper()

	runtimeDir, err := os.MkdirTemp(".", "caddydclient-rt-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })

	sockDir := filepath.Join(runtimeDir, "kcaddy")
	require.NoError(t, os.MkdirAll(sockDir, 0o700))
	sockPath := filepath.Join(sockDir, SocketName)

	ln, err := net.Listen("unix", sockPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
	return &Client{}
}

func TestClient_Status(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/status", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		_ = json.NewEncoder(w).Encode(StatusResponse{
			State:          "running",
			CaddyPID:       42,
			KcaddydPID:     7,
			ConfigPath:     "/etc/kcaddy.yaml",
			ConfigSHA256:   "abc",
			KcaddydVersion: "vtest",
		})
	})
	client := startFakeCaddyd(t, mux)

	got, err := client.Status(context.Background())
	require.NoError(t, err)
	require.Equal(t, "running", got.State)
	require.Equal(t, 42, got.CaddyPID)
	require.Equal(t, "vtest", got.KcaddydVersion)
}

func TestClient_Reload_Conflict(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/reload", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(ReloadResponse{
			OK: false, DurationMs: 3, ErrorSummary: "config invalid",
		})
	})
	client := startFakeCaddyd(t, mux)

	_, err := client.Reload(context.Background(), false)
	require.Error(t, err)
	require.Contains(t, err.Error(), "config invalid")
}

func TestClient_ErrUnreachable_NoSocket(t *testing.T) {
	client := &Client{SocketPath: filepath.Join(t.TempDir(), "missing.sock")}

	_, err := client.Status(context.Background())
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrUnreachable))
}

func TestClient_ErrUnreachable_NoXDG(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")

	_, err := New().Status(context.Background())
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrUnreachable))
}
