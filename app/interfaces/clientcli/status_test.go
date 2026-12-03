package clientcli

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// startFakeLocalControl starts a bare HTTP-over-UDS server (independent of
// agentcli/local — clientcli must stay isolated) that answers
// /local/v1/status, and points XDG_RUNTIME_DIR at a temp dir so
// defaultSocketPath() resolves to it. No TCP port is opened.
func startFakeLocalControl(t *testing.T, handler http.Handler) {
	t.Helper()

	runtimeDir := t.TempDir()
	sockDir := filepath.Join(runtimeDir, "kcaddy")
	require.NoError(t, os.MkdirAll(sockDir, 0o700))
	sockPath := filepath.Join(sockDir, udsSocketName)

	ln, err := net.Listen("unix", sockPath)
	require.NoError(t, err)
	t.Cleanup(func() { ln.Close() })

	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
}

func TestStatusCmd_LocalUDS_NoNetwork(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "version": "vtest"})
	})
	startFakeLocalControl(t, mux)

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"status"})

	require.NoError(t, cmd.Execute())
	require.Contains(t, buf.String(), "kcaddy-agent (local)")
	require.Contains(t, buf.String(), "status:  ok")
	require.Contains(t, buf.String(), "version: vtest")
}

func TestStatusCmd_LocalUnreachable_NoXDGRuntimeDir(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"status"})

	err := cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "kcaddy-agent not reachable on UDS")
}

func TestStatusCmd_LocalUnreachable_NoSocketListening(t *testing.T) {
	// XDG_RUNTIME_DIR is valid, but nothing is listening at the socket path.
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"status"})

	err := cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "kcaddy-agent not reachable on UDS")
}

func TestStatusCmd_Remote_UsesServerFlag(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/readyz", r.URL.Path)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ready", "storage": "memory"})
	}))
	defer remote.Close()

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"status", "--server", remote.URL})

	require.NoError(t, cmd.Execute())
	require.Contains(t, buf.String(), "kcaddy-mgt ("+remote.URL+")")
	require.Contains(t, buf.String(), "status:  ready")
	require.Contains(t, buf.String(), "storage: memory")
}
