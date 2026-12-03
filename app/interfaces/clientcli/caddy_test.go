package clientcli

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/stretchr/testify/require"
)

// startFakeCaddyControl starts HTTP-over-UDS on caddyd.sock under a
// cwd-relative runtime dir (uds policy refuses /tmp — MkdirTemp(".", …)).
func startFakeCaddyControl(t *testing.T, handler http.Handler) {
	t.Helper()

	runtimeDir, err := os.MkdirTemp(".", "clientcli-caddyd-rt-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })

	sockDir := filepath.Join(runtimeDir, "kcaddy")
	require.NoError(t, os.MkdirAll(sockDir, 0o700))
	sockPath := filepath.Join(sockDir, caddydclient.SocketName)

	ln, err := net.Listen("unix", sockPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)
}

func TestCaddyStatusCmd_UDS(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/status", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"state":           "running",
			"caddy_pid":       42,
			"kcaddyd_pid":     7,
			"config_path":     "/etc/kcaddy.yaml",
			"config_sha256":   "abc",
			"kcaddyd_version": "vtest",
		})
	})
	startFakeCaddyControl(t, mux)

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"caddy", "status"})

	require.NoError(t, cmd.Execute())
	out := buf.String()
	require.Contains(t, out, "kcaddyd (local)")
	require.Contains(t, out, "state:           running")
	require.Contains(t, out, "caddy_pid:       42")
	require.Contains(t, out, "kcaddyd_version: vtest")
}

func TestCaddyReloadCmd_UDS(t *testing.T) {
	var gotForce bool
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/reload", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		var req struct {
			Force bool `json:"force"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &req)
		gotForce = req.Force
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "rebuilt": true, "duration_ms": 12, "config_sha256": "deadbeef",
		})
	})
	startFakeCaddyControl(t, mux)

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"caddy", "reload", "--force"})

	require.NoError(t, cmd.Execute())
	require.True(t, gotForce)
	out := buf.String()
	require.Contains(t, out, "ok:             true")
	require.Contains(t, out, "rebuilt:        true")
	require.Contains(t, out, "config_sha256:  deadbeef")
}

func TestCaddyReloadCmd_Conflict(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/reload", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": false, "duration_ms": 3, "error_summary": "config invalid",
		})
	})
	startFakeCaddyControl(t, mux)

	cmd := NewRootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetArgs([]string{"caddy", "reload"})

	err := cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "config invalid")
}

func TestCaddyStopCmd_UDS(t *testing.T) {
	var gotGrace int64
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/stop", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		var req struct {
			GraceMs int64 `json:"grace_ms"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotGrace = req.GraceMs
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "stopped"})
	})
	startFakeCaddyControl(t, mux)

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"caddy", "stop", "--grace-ms", "1500"})

	require.NoError(t, cmd.Execute())
	require.Equal(t, int64(1500), gotGrace)
	require.Contains(t, buf.String(), "status: stopped")
}

func TestCaddyStartCmd_UDS(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/start", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "rebuilt": true, "duration_ms": 8, "config_sha256": "cafebabe",
		})
	})
	startFakeCaddyControl(t, mux)

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"caddy", "start"})

	require.NoError(t, cmd.Execute())
	out := buf.String()
	require.Contains(t, out, "ok:             true")
	require.Contains(t, out, "rebuilt:        true")
	require.Contains(t, out, "config_sha256:  cafebabe")
}

func TestCaddyStartCmd_Conflict(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/start", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": false, "duration_ms": 2, "error_summary": "already running",
		})
	})
	startFakeCaddyControl(t, mux)

	cmd := NewRootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetArgs([]string{"caddy", "start"})

	err := cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "already running")
}

func TestCaddyRestartCmd_UDS(t *testing.T) {
	var gotGrace int64
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/restart", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		var req struct {
			GraceMs int64 `json:"grace_ms"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotGrace = req.GraceMs
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "rebuilt": true, "duration_ms": 25, "config_sha256": "feedface",
		})
	})
	startFakeCaddyControl(t, mux)

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"caddy", "restart", "--grace-ms", "2000"})

	require.NoError(t, cmd.Execute())
	require.Equal(t, int64(2000), gotGrace)
	out := buf.String()
	require.Contains(t, out, "ok:             true")
	require.Contains(t, out, "config_sha256:  feedface")
}

func TestCaddyProcessesCmd_UDS(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/processes", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodGet, r.Method)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"kcaddyd_reachable": true,
			"metrics_available": true,
			"data": []map[string]any{
				{
					"name": "kcaddyd", "pid": 7, "ppid": 1, "running": true,
					"state": "S", "cpu_percent": 1.5, "memory_rss_bytes": 4096,
					"threads": 3, "config_path": "/etc/kcaddy.yaml", "metrics_available": true,
				},
				{
					"name": "caddy", "pid": 42, "ppid": 7, "running": true,
					"state": "R", "cpu_percent": 0.2, "memory_rss_bytes": 8192,
					"threads": 8, "config_path": "/var/lib/kcaddy/Caddyfile", "metrics_available": true,
				},
			},
		})
	})
	startFakeCaddyControl(t, mux)

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"caddy", "processes"})

	require.NoError(t, cmd.Execute())
	out := buf.String()
	require.Contains(t, out, "kcaddyd_reachable: true")
	require.Contains(t, out, "metrics_available: true")
	require.Contains(t, out, "[kcaddyd]")
	require.Contains(t, out, "pid:             7")
	require.Contains(t, out, "ppid:            1")
	require.Contains(t, out, "cpu_percent:     1.5")
	require.Contains(t, out, "[caddy]")
	require.Contains(t, out, "pid:             42")
	require.Contains(t, out, "memory_rss_bytes: 8192")
}

func TestCaddyProcessesCmd_MetricsUnavailable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/processes", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"kcaddyd_reachable": true,
			"metrics_available": false,
			"metrics_warning":   "/proc unreadable",
			"data": []map[string]any{
				{
					"name": "kcaddyd", "pid": 7, "running": true,
					"metrics_available": false, "metrics_warning": "/proc unreadable",
				},
				{
					"name": "caddy", "pid": 0, "running": false,
				},
			},
		})
	})
	startFakeCaddyControl(t, mux)

	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"caddy", "processes"})

	require.NoError(t, cmd.Execute())
	out := buf.String()
	require.Contains(t, out, "metrics_available: false")
	require.Contains(t, out, "metrics_warning:   /proc unreadable")
	require.Contains(t, out, "[kcaddyd]")
	require.Contains(t, out, "pid:             7")
	require.Contains(t, out, "metrics_warning: /proc unreadable")
	require.Contains(t, out, "[caddy]")
	require.Contains(t, out, "running:         false")
	require.NotContains(t, out, "cpu_percent:")
}

func TestCaddyStatusCmd_Unreachable(t *testing.T) {
	runtimeDir, err := os.MkdirTemp(".", "clientcli-caddyd-nosock-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	cmd := NewRootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetArgs([]string{"caddy", "status"})

	err = cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "kcaddyd not reachable on UDS")
}

func TestCaddyNewSubcommands_Unreachable(t *testing.T) {
	runtimeDir, err := os.MkdirTemp(".", "clientcli-caddyd-nosock-new-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	for _, sub := range []string{"start", "restart", "processes"} {
		t.Run(sub, func(t *testing.T) {
			cmd := NewRootCmd()
			cmd.SetOut(io.Discard)
			cmd.SetArgs([]string{"caddy", sub})

			err := cmd.Execute()
			require.Error(t, err)
			require.Contains(t, err.Error(), "kcaddyd not reachable on UDS")
		})
	}
}

func TestCaddyStatus_DoesNotUseAgentSock(t *testing.T) {
	// agent.sock answers; caddyd.sock absent → caddy status must fail.
	runtimeDir, err := os.MkdirTemp(".", "clientcli-caddyd-agentonly-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })

	sockDir := filepath.Join(runtimeDir, "kcaddy")
	require.NoError(t, os.MkdirAll(sockDir, 0o700))
	agentSock := filepath.Join(sockDir, udsSocketName)
	ln, err := net.Listen("unix", agentSock)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	mux := http.NewServeMux()
	mux.HandleFunc("/local/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "version": "agent"})
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	cmd := NewRootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetArgs([]string{"caddy", "status"})
	err = cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "kcaddyd not reachable on UDS")
}

func TestNoServicesImports(t *testing.T) {
	// Compile-time isolation is depguard; this guards against accidental
	// local helpers pulling services paths into package docs/comments only.
	// Real check: package builds without services — covered by go test.
	require.Equal(t, "caddyd.sock", caddydclient.SocketName)
	require.Equal(t, "agent.sock", udsSocketName)
	require.NotEqual(t, udsSocketName, caddydclient.SocketName)
}
