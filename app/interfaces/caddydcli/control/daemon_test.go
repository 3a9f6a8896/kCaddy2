package control_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/caddydcli/control"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyops"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyproc"
	"github.com/3a9f6a8896/kcaddy2/app/services/procmetrics"
	"github.com/stretchr/testify/require"
)

type fakeProc struct {
	mu        sync.Mutex
	running   bool
	pid       int
	config    string
	reloadErr error
	configs   []string
	startCtx  context.Context
}

func (f *fakeProc) Start(ctx context.Context, configPath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.startCtx = ctx
	f.running = true
	f.pid = 4242
	f.config = configPath
	f.configs = append(f.configs, "start:"+configPath)
	return nil
}

func (f *fakeProc) Reload(_ context.Context, configPath string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reloadErr != nil {
		f.configs = append(f.configs, "reload-fail:"+configPath)
		return f.reloadErr
	}
	f.config = configPath
	f.configs = append(f.configs, "reload:"+configPath)
	return nil
}

func (f *fakeProc) Stop(_ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = false
	f.pid = 0
	return nil
}

func (f *fakeProc) Status() caddyproc.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return caddyproc.Status{Running: f.running, PID: f.pid, ConfigPath: f.config}
}

func TestReload_PersistsOpsWhenStoreSet(t *testing.T) {
	dir := t.TempDir()
	caddyfile := filepath.Join(dir, "Caddyfile")
	require.NoError(t, os.WriteFile(caddyfile, []byte("localhost\n"), 0o644))

	ops, err := caddyops.Open(context.Background(), filepath.Join(dir, "ops.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = ops.Close() })
	daemonID, err := ops.EnsureDaemonInstance(context.Background(), "cfg.yaml", "test", 0)
	require.NoError(t, err)

	proc := &fakeProc{}
	d := &control.Daemon{
		ConfigPath:  filepath.Join(dir, "kcaddy.yaml"),
		Proc:        proc,
		Ops:         ops,
		OpsDaemonID: daemonID,
		Build: func(opts caddycompile.Options) (*caddycompile.Result, error) {
			return &caddycompile.Result{
				Valid: true, Built: true, ConfigHash: "abc", OutputRoot: dir,
			}, nil
		},
	}
	require.NoError(t, d.Start(context.Background()))
	resp, err := d.Reload(context.Background(), false)
	require.NoError(t, err)
	require.True(t, resp.OK)

	var nBuild, nReload int64
	require.NoError(t, ops.DB().Model(&caddyops.BuildRun{}).Count(&nBuild).Error)
	require.NoError(t, ops.DB().Model(&caddyops.ReloadEvent{}).Count(&nReload).Error)
	require.Equal(t, int64(1), nBuild)
	require.Equal(t, int64(1), nReload)
}

func TestReload_HappyPath(t *testing.T) {
	dir := t.TempDir()
	caddyfile := filepath.Join(dir, "Caddyfile")
	require.NoError(t, os.WriteFile(caddyfile, []byte("localhost\n"), 0o644))

	proc := &fakeProc{}
	d := &control.Daemon{
		ConfigPath: filepath.Join(dir, "kcaddy.yaml"),
		Proc:       proc,
		Build: func(opts caddycompile.Options) (*caddycompile.Result, error) {
			return &caddycompile.Result{
				Valid: true, Built: true, ConfigHash: "abc", OutputRoot: dir,
			}, nil
		},
	}
	require.NoError(t, d.Start(context.Background()))
	resp, err := d.Reload(context.Background(), false)
	require.NoError(t, err)
	require.True(t, resp.OK)
	require.True(t, resp.Rebuilt)
	require.Equal(t, "abc", resp.ConfigSHA256)
	require.Contains(t, proc.configs, "reload:"+caddyfile)

	st := d.Status("unix://test")
	require.Equal(t, "running", st.State)
	require.Equal(t, 4242, st.CaddyPID)
	require.NotNil(t, st.LastReloadOK)
	require.True(t, *st.LastReloadOK)
}

func TestReload_FailureKeepsPriorConfig(t *testing.T) {
	dir := t.TempDir()
	caddyfile := filepath.Join(dir, "Caddyfile")
	require.NoError(t, os.WriteFile(caddyfile, []byte("localhost\n"), 0o644))

	proc := &fakeProc{reloadErr: errors.New("caddy reload: refused")}
	d := &control.Daemon{
		ConfigPath: filepath.Join(dir, "kcaddy.yaml"),
		Proc:       proc,
		Build: func(opts caddycompile.Options) (*caddycompile.Result, error) {
			return &caddycompile.Result{
				Valid: true, Built: true, ConfigHash: "newhash", OutputRoot: dir,
			}, nil
		},
	}
	require.NoError(t, d.Start(context.Background()))
	prior := proc.config

	resp, err := d.Reload(context.Background(), true)
	require.Error(t, err)
	require.False(t, resp.OK)
	require.Contains(t, resp.ErrorSummary, "refused")

	// Prior config path still what Start set; process still running.
	require.True(t, proc.Status().Running)
	require.Equal(t, prior, proc.config)
	st := d.Status("")
	require.Equal(t, "degraded", st.State)
	require.NotNil(t, st.LastReloadOK)
	require.False(t, *st.LastReloadOK)
}

func TestEffectiveConfig_PathAndHashNoBody(t *testing.T) {
	dir := t.TempDir()
	caddyfile := filepath.Join(dir, "Caddyfile")
	body := []byte("localhost {\n}\n")
	require.NoError(t, os.WriteFile(caddyfile, body, 0o644))

	d := &control.Daemon{
		ConfigPath: filepath.Join(dir, "kcaddy.yaml"),
		Proc:       &fakeProc{},
		Build: func(opts caddycompile.Options) (*caddycompile.Result, error) {
			return &caddycompile.Result{Valid: true, ConfigHash: "x", OutputRoot: dir}, nil
		},
	}
	require.NoError(t, d.Start(context.Background()))
	eff, err := d.EffectiveConfig()
	require.NoError(t, err)
	require.Equal(t, caddyfile, eff.Path)
	require.NotEmpty(t, eff.SHA256)
	require.Equal(t, int64(len(body)), eff.SizeBytes)
	// Ensure JSON encoding does not include a body field.
	raw, err := json.Marshal(eff)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "localhost")
	require.Contains(t, string(raw), `"path"`)
	require.Contains(t, string(raw), `"sha256"`)
}

func TestSocketNameDistinctFromAgent(t *testing.T) {
	require.Equal(t, "caddyd.sock", control.SocketName)
	require.NotEqual(t, "agent.sock", control.SocketName)
}

func TestStatus_DowngradesWhenChildDead(t *testing.T) {
	dir := t.TempDir()
	proc := &fakeProc{}
	d := &control.Daemon{
		ConfigPath: filepath.Join(dir, "kcaddy.yaml"),
		Proc:       proc,
		Build: func(opts caddycompile.Options) (*caddycompile.Result, error) {
			return &caddycompile.Result{Valid: true, ConfigHash: "h", OutputRoot: dir}, nil
		},
	}
	require.NoError(t, d.Start(context.Background()))
	st := d.Status("unix://test")
	require.Equal(t, "running", st.State)
	require.Equal(t, 4242, st.CaddyPID)

	// Simulate spontaneous child exit (Manager would reap; fake flips Running/PID).
	proc.mu.Lock()
	proc.running = false
	proc.pid = 0
	proc.mu.Unlock()

	st = d.Status("unix://test")
	require.Equal(t, "stopped", st.State)
	require.Zero(t, st.CaddyPID)
}

func TestServer_StatusOverUDS(t *testing.T) {
	// uds refuses runtime dirs under /tmp — use a cwd-relative temp.
	runtimeDir, err := os.MkdirTemp(".", "caddyd-uds-rt-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Caddyfile"), []byte("#\n"), 0o644))
	d := &control.Daemon{
		ConfigPath: filepath.Join(dir, "kcaddy.yaml"),
		Proc:       &fakeProc{},
		Build: func(opts caddycompile.Options) (*caddycompile.Result, error) {
			return &caddycompile.Result{Valid: true, ConfigHash: "h", OutputRoot: dir}, nil
		},
	}
	require.NoError(t, d.Start(context.Background()))

	srv := control.NewServer(d, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ctx, false) }()

	var sock string
	require.Eventually(t, func() bool {
		select {
		case err := <-errCh:
			t.Fatalf("serve failed early: %v", err)
		default:
		}
		var err error
		sock, err = control.ResolveSocketPath()
		if err != nil {
			return false
		}
		_, err = os.Stat(sock)
		return err == nil
	}, 2*time.Second, 20*time.Millisecond)

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sock)
			},
		},
		Timeout: time.Second,
	}
	resp, err := client.Get("http://local/local/v1/status")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var st control.StatusResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&st))
	require.Equal(t, "running", st.State)
	require.Equal(t, sock, st.UDSPath)

	cancel()
	select {
	case <-errCh:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop")
	}
}

// Regression: when Caddy is stopped, Reload must Start with a context that survives
// request cancellation (caddyproc uses CommandContext — cancelled parent kills child).
func TestReload_WhenStopped_StartUsesDetachedContext(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Caddyfile"), []byte("#\n"), 0o644))

	proc := &fakeProc{} // running=false
	d := &control.Daemon{
		ConfigPath: filepath.Join(dir, "kcaddy.yaml"),
		Proc:       proc,
		Build: func(opts caddycompile.Options) (*caddycompile.Result, error) {
			return &caddycompile.Result{Valid: true, Built: true, ConfigHash: "h", OutputRoot: dir}, nil
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	resp, err := d.Reload(ctx, true)
	require.NoError(t, err)
	require.True(t, resp.OK)
	require.True(t, resp.Rebuilt)

	cancel()
	require.NotNil(t, proc.startCtx)
	require.NoError(t, proc.startCtx.Err(), "start ctx must outlive cancelled reload request")
	require.True(t, proc.Status().Running)
}

type restartFakeProc struct {
	fakeProc
	starts int
}

func (f *restartFakeProc) Start(ctx context.Context, configPath string) error {
	f.starts++
	if err := f.fakeProc.Start(ctx, configPath); err != nil {
		return err
	}
	f.mu.Lock()
	f.pid = 5000 + f.starts
	f.mu.Unlock()
	return nil
}

func testDaemon(t *testing.T, dir string, proc control.Proc) *control.Daemon {
	t.Helper()
	return &control.Daemon{
		ConfigPath: filepath.Join(dir, "kcaddy.yaml"),
		Proc:       proc,
		Build: func(opts caddycompile.Options) (*caddycompile.Result, error) {
			return &caddycompile.Result{
				Valid: true, Built: true, ConfigHash: "abc", OutputRoot: dir,
			}, nil
		},
	}
}

func TestRestart_HappyPath(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Caddyfile"), []byte("#\n"), 0o644))

	proc := &restartFakeProc{}
	d := testDaemon(t, dir, proc)
	require.NoError(t, d.Start(context.Background()))
	firstPID := proc.pid

	resp, err := d.Restart(context.Background(), time.Millisecond)
	require.NoError(t, err)
	require.True(t, resp.OK)
	require.True(t, resp.Rebuilt)
	require.NotEqual(t, firstPID, proc.pid)
	require.True(t, proc.Status().Running)
	require.Equal(t, "abc", resp.ConfigSHA256)

	st := d.Status("")
	require.Equal(t, "running", st.State)
	require.Equal(t, proc.pid, st.CaddyPID)
}

func TestStart_OnStoppedChild(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Caddyfile"), []byte("#\n"), 0o644))

	proc := &fakeProc{}
	d := testDaemon(t, dir, proc)
	require.False(t, proc.Status().Running)

	require.NoError(t, d.Start(context.Background()))
	require.True(t, proc.Status().Running)
	require.Equal(t, 4242, proc.Status().PID)

	st := d.Status("")
	require.Equal(t, "running", st.State)
	require.Equal(t, 4242, st.CaddyPID)
}

func writeProcFixture(t *testing.T, root string, pid int, statLine string, cpuTotal uint64) {
	t.Helper()
	pidDir := filepath.Join(root, fmt.Sprintf("%d", pid))
	require.NoError(t, os.MkdirAll(pidDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(pidDir, "stat"), []byte(statLine), 0o644))
	global := fmt.Sprintf("cpu  %d 0 0 0 0 0 0 0 0 0\nbtime 1700000000\n", cpuTotal)
	require.NoError(t, os.WriteFile(filepath.Join(root, "stat"), []byte(global), 0o644))
}

func buildStatLine(pid, ppid int, state string, utime, stime uint64, threads int, starttime uint64, rssPages int64) string {
	return fmt.Sprintf(
		"%d (kcaddyd) %s %d 0 0 0 0 0 0 0 0 0 %d %d 0 0 0 0 %d 0 %d 5000000 %d 0 0 0 0 0 0 0\n",
		pid, state, ppid, utime, stime, threads, starttime, rssPages,
	)
}

func TestProcesses_OutputShape(t *testing.T) {
	dir := t.TempDir()
	procRoot := t.TempDir()
	kpid := os.Getpid()
	caddyPID := 88001
	lineK := buildStatLine(kpid, 1, "R", 100, 50, 2, 200, 128)
	lineC := buildStatLine(caddyPID, kpid, "S", 200, 100, 4, 300, 256)
	writeProcFixture(t, procRoot, kpid, lineK, 100000)
	writeProcFixture(t, procRoot, caddyPID, lineC, 100000)

	proc := &fakeProc{running: true, pid: caddyPID, config: "/cfg/Caddyfile"}
	d := testDaemon(t, dir, proc)
	d.ProcMetrics = procmetrics.New(procmetrics.WithProcRoot(procRoot))

	list := d.Processes()
	require.True(t, list.KcaddydReachable)
	require.True(t, list.MetricsAvailable)
	require.Len(t, list.Data, 2)

	require.Equal(t, "kcaddyd", list.Data[0].Name)
	require.Equal(t, kpid, list.Data[0].PID)
	require.True(t, list.Data[0].Running)
	require.True(t, list.Data[0].MetricsAvailable)
	require.Equal(t, 1, list.Data[0].PPID)
	require.Equal(t, "R", list.Data[0].State)

	require.Equal(t, "caddy", list.Data[1].Name)
	require.Equal(t, caddyPID, list.Data[1].PID)
	require.True(t, list.Data[1].Running)
	require.True(t, list.Data[1].MetricsAvailable)
	require.Equal(t, kpid, list.Data[1].PPID)
	require.Equal(t, "/cfg/Caddyfile", list.Data[1].ConfigPath)
}

func TestProcesses_MetricsUnavailable(t *testing.T) {
	dir := t.TempDir()
	procRoot := t.TempDir()
	kpid := os.Getpid()
	// No /proc fixtures — Sample fails for kcaddyd pid.

	proc := &fakeProc{running: false, pid: 0}
	d := testDaemon(t, dir, proc)
	d.ProcMetrics = procmetrics.New(procmetrics.WithProcRoot(procRoot))

	list := d.Processes()
	require.False(t, list.MetricsAvailable)
	require.NotEmpty(t, list.MetricsWarning)
	require.Len(t, list.Data, 2)

	require.Equal(t, "kcaddyd", list.Data[0].Name)
	require.Equal(t, kpid, list.Data[0].PID)
	require.True(t, list.Data[0].Running)
	require.False(t, list.Data[0].MetricsAvailable)
	require.NotEmpty(t, list.Data[0].MetricsWarning)

	require.Equal(t, "caddy", list.Data[1].Name)
	require.Zero(t, list.Data[1].PID)
	require.False(t, list.Data[1].Running)
}

func TestProcesses_CaddyNotRunningUsesProcStatus(t *testing.T) {
	dir := t.TempDir()
	proc := &fakeProc{running: false, pid: 0}
	d := testDaemon(t, dir, proc)

	list := d.Processes()
	require.Equal(t, "caddy", list.Data[1].Name)
	require.False(t, list.Data[1].Running)
	require.Zero(t, list.Data[1].PID)
}

func TestServer_StartRestartProcessesOverUDS(t *testing.T) {
	runtimeDir, err := os.MkdirTemp(".", "caddyd-uds-rt-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtimeDir) })
	t.Setenv("XDG_RUNTIME_DIR", runtimeDir)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Caddyfile"), []byte("#\n"), 0o644))
	proc := &restartFakeProc{}
	d := testDaemon(t, dir, proc)

	srv := control.NewServer(d, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ctx, false) }()

	var sock string
	require.Eventually(t, func() bool {
		sock, err = control.ResolveSocketPath()
		if err != nil {
			return false
		}
		c, dialErr := net.Dial("unix", sock)
		if dialErr != nil {
			return false
		}
		_ = c.Close()
		return true
	}, 2*time.Second, 20*time.Millisecond)

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sock)
			},
		},
		Timeout: time.Second,
	}

	post := func(path string, body any) *http.Response {
		var rdr *strings.Reader
		if body != nil {
			raw, mErr := json.Marshal(body)
			require.NoError(t, mErr)
			rdr = strings.NewReader(string(raw))
		} else {
			rdr = strings.NewReader("")
		}
		req, reqErr := http.NewRequest(http.MethodPost, "http://local"+path, rdr)
		require.NoError(t, reqErr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, doErr := client.Do(req)
		require.NoError(t, doErr)
		return resp
	}

	startResp := post("/local/v1/start", nil)
	require.Equal(t, http.StatusOK, startResp.StatusCode)
	var startOut control.ReloadResponse
	require.NoError(t, json.NewDecoder(startResp.Body).Decode(&startOut))
	startResp.Body.Close()
	require.True(t, startOut.OK)

	restartResp := post("/local/v1/restart", map[string]any{"grace_ms": 1})
	require.Equal(t, http.StatusOK, restartResp.StatusCode)
	var restartOut control.ReloadResponse
	require.NoError(t, json.NewDecoder(restartResp.Body).Decode(&restartOut))
	restartResp.Body.Close()
	require.True(t, restartOut.OK)

	procResp, err := client.Get("http://local/local/v1/processes")
	require.NoError(t, err)
	defer procResp.Body.Close()
	require.Equal(t, http.StatusOK, procResp.StatusCode)
	var plist control.ProcessList
	require.NoError(t, json.NewDecoder(procResp.Body).Decode(&plist))
	require.Len(t, plist.Data, 2)

	cancel()
	select {
	case <-errCh:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop")
	}
}
