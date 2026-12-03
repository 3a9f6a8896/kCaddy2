package httpapi_test

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/webui"
	"github.com/3a9f6a8896/kcaddy2/app/services/framework"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// devConsoleServer builds a memory-mode Server on an isolated mgmt root.
func devConsoleServer(t *testing.T, cfg *config.Config) *httpapi.Server {
	t.Helper()
	root := t.TempDir()
	t.Setenv("KCADDY_ROOT", root)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfgPath := filepath.Join(root, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("paths:\n  root: "+root+"\n"), 0o600))
	svc, err := mgmt.NewWithConfigPath(t.TempDir(), cfgPath, nil)
	require.NoError(t, err)
	return httpapi.NewWithMgmt(cfg, zap.NewNop(), svc)
}

// devConsolePair returns the main handler and the DEV console handler of one
// Server, wired the way Run wires them: the DEV handler delegates to the one
// main router.
func devConsolePair(t *testing.T, cfg *config.Config) (mainH, devH http.Handler) {
	t.Helper()
	require.NoError(t, cfg.Validate())
	srv := devConsoleServer(t, cfg)
	mainH = srv.Handler()
	return mainH, srv.DevConsoleHandler(mainH)
}

func devConsoleConfig(t *testing.T) *config.Config {
	t.Helper()
	cfg := teamConfig(t)
	cfg.DevConsole.Bind = "127.0.0.1:7771"
	return cfg
}

// devDo sends a request the way a browser on the DEV origin would (Host is
// the DEV port; no socket is opened).
func devDo(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = "127.0.0.1:7771"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func embeddedIndex(t *testing.T, fsys fs.FS, name string) string {
	t.Helper()
	raw, err := fs.ReadFile(fsys, name)
	require.NoError(t, err)
	return string(raw)
}

func TestDevConsole_ServesDistNextWithSPAFallback(t *testing.T) {
	mainH, devH := devConsolePair(t, devConsoleConfig(t))
	devIndex := embeddedIndex(t, webui.DistNext, "distnext/index.html")
	mainIndex := embeddedIndex(t, webui.Dist, "dist/index.html")
	require.NotEmpty(t, devIndex)

	root := devDo(devH, http.MethodGet, "/", "")
	assert.Equal(t, http.StatusOK, root.Code)
	assert.Equal(t, devIndex, root.Body.String())

	deep := devDo(devH, http.MethodGet, "/configuration/scenarios", "")
	assert.Equal(t, http.StatusOK, deep.Code)
	assert.Equal(t, devIndex, deep.Body.String(), "SPA fallback serves the distnext index")

	head := devDo(devH, http.MethodHead, "/configuration/scenarios", "")
	assert.Equal(t, http.StatusOK, head.Code)

	// The main handler keeps serving webui/dist, DEV bind set or not.
	mainRoot := devDo(mainH, http.MethodGet, "/", "")
	assert.Equal(t, http.StatusOK, mainRoot.Code)
	assert.Equal(t, mainIndex, mainRoot.Body.String())
	if mainIndex != devIndex {
		assert.NotEqual(t, mainRoot.Body.String(), root.Body.String())
	}
}

func TestDevConsole_NonAPIMutationsAre404(t *testing.T) {
	_, devH := devConsolePair(t, devConsoleConfig(t))
	devIndex := embeddedIndex(t, webui.DistNext, "distnext/index.html")

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := devDo(devH, method, "/anything", "")
		assert.Equal(t, http.StatusNotFound, rec.Code, method)
		assert.NotEqual(t, devIndex, rec.Body.String(), method)
	}
}

func TestDevConsole_DelegatesAPIAndProbesToMainRouter(t *testing.T) {
	mainH, devH := devConsolePair(t, devConsoleConfig(t))
	devIndex := embeddedIndex(t, webui.DistNext, "distnext/index.html")

	t.Run("mgmt_engagements_same_as_main", func(t *testing.T) {
		viaDev := devDo(devH, http.MethodGet, "/api/v1/mgmt/engagements", "")
		viaMain := devDo(mainH, http.MethodGet, "/api/v1/mgmt/engagements", "")
		require.Equal(t, http.StatusOK, viaMain.Code)
		assert.Equal(t, viaMain.Code, viaDev.Code)
		assert.Contains(t, viaDev.Body.String(), `"data"`)
		assert.Equal(t, viaMain.Body.String(), viaDev.Body.String())
	})

	t.Run("unknown_api_path_is_404_not_spa", func(t *testing.T) {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := devDo(devH, method, "/api/v1/nope", "")
			assert.Equal(t, http.StatusNotFound, rec.Code, method)
			assert.NotEqual(t, devIndex, rec.Body.String(), method)
		}
	})

	t.Run("probes", func(t *testing.T) {
		ready := devDo(devH, http.MethodGet, "/readyz", "")
		assert.Equal(t, http.StatusOK, ready.Code)
		assert.Contains(t, ready.Body.String(), `"status":"ready"`)
		for _, p := range []string{"/livez", "/healthz"} {
			rec := devDo(devH, http.MethodGet, p, "")
			assert.Equal(t, http.StatusOK, rec.Code, p)
			assert.Contains(t, rec.Body.String(), `"status":"ok"`, p)
		}
	})

	t.Run("metrics_path", func(t *testing.T) {
		rec := devDo(devH, http.MethodGet, "/metrics", "")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "# HELP")
		assert.NotEqual(t, devIndex, rec.Body.String())
	})
}

// With metrics disabled the main router has no metrics route, so the path is
// an ordinary SPA path: the DEV listener must answer with its own build, not
// fall through to the production console.
func TestDevConsole_MetricsDisabledPathIsDevSPA(t *testing.T) {
	cfg := devConsoleConfig(t)
	cfg.Observability.Metrics.Enabled = false
	_, devH := devConsolePair(t, cfg)

	rec := devDo(devH, http.MethodGet, "/metrics", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, embeddedIndex(t, webui.DistNext, "distnext/index.html"), rec.Body.String())
}

// One router, one mgmt.Service, one engagement hub: a write through either
// listener is visible through the other.
func TestDevConsole_SharesEngagementHubWithMain(t *testing.T) {
	mainH, devH := devConsolePair(t, devConsoleConfig(t))

	created := devDo(devH, http.MethodPost, "/api/v1/mgmt/engagements", `{"name":"via dev console"}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())

	viaMain := devDo(mainH, http.MethodGet, "/api/v1/mgmt/engagements", "")
	require.Equal(t, http.StatusOK, viaMain.Code)
	assert.Contains(t, viaMain.Body.String(), "via dev console")

	createdMain := devDo(mainH, http.MethodPost, "/api/v1/mgmt/engagements", `{"name":"via main console"}`)
	require.Equal(t, http.StatusCreated, createdMain.Code, createdMain.Body.String())

	viaDev := devDo(devH, http.MethodGet, "/api/v1/mgmt/engagements", "")
	require.Equal(t, http.StatusOK, viaDev.Code)
	assert.Contains(t, viaDev.Body.String(), "via dev console")
	assert.Contains(t, viaDev.Body.String(), "via main console")
}

// The control gate is keyed on server.host, so a non-loopback DEV bind gets
// exactly the main listener's answer.
func TestDevConsole_ControlGateMatchesMain(t *testing.T) {
	cfg := teamConfig(t)
	cfg.Server.Host = "0.0.0.0"
	cfg.Server.AllowPublicMgmtControl = false
	cfg.DevConsole.Bind = "0.0.0.0:7771"
	mainH, devH := devConsolePair(t, cfg)

	const body = `{"content":"paths:\n  root: /nowhere\n"}`
	viaDev := devDo(devH, http.MethodPut, "/api/v1/mgmt/config/kcaddy", body)
	viaMain := devDo(mainH, http.MethodPut, "/api/v1/mgmt/config/kcaddy", body)

	assert.Equal(t, http.StatusForbidden, viaDev.Code)
	assert.Contains(t, viaDev.Body.String(), `"mgmt_control_bind_required"`)
	assert.Equal(t, viaMain.Code, viaDev.Code)
	assert.Equal(t, viaMain.Body.String(), viaDev.Body.String())
}

// --- Run: real listeners -----------------------------------------------------

// freeLoopbackAddr reserves a loopback port, releases it and returns it.
func freeLoopbackAddr(t *testing.T) (addr string, port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	tcp := ln.Addr().(*net.TCPAddr)
	require.NoError(t, ln.Close())
	return tcp.String(), tcp.Port
}

// runConfig is the default config on free loopback ports (never 7770/9080).
func runConfig(t *testing.T) (cfg *config.Config, mainAddr, portalAddr string) {
	t.Helper()
	cfg = teamConfig(t)
	var mainPort int
	mainAddr, mainPort = freeLoopbackAddr(t)
	portalAddr, _ = freeLoopbackAddr(t)
	cfg.Server.Port = mainPort
	cfg.Portal.Bind = portalAddr
	return cfg, mainAddr, portalAddr
}

// portalEnabled mirrors Server.moduleEnabled("portal") for the embedded manifest.
func portalEnabled(t *testing.T) bool {
	t.Helper()
	m, err := framework.Load()
	require.NoError(t, err)
	return m.ModuleEnabled("portal")
}

// ownListeningTCPPorts returns the TCP ports this process currently listens
// on, read from /proc (socket inodes of our fds joined with the kernel's TCP
// tables). ok is false where /proc is unavailable.
func ownListeningTCPPorts() (ports map[int]bool, ok bool) {
	fds, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return nil, false
	}
	inodes := map[string]bool{}
	for _, fd := range fds {
		link, err := os.Readlink("/proc/self/fd/" + fd.Name())
		if err != nil || !strings.HasPrefix(link, "socket:[") {
			continue
		}
		inodes[strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]")] = true
	}
	ports = map[int]bool{}
	for _, table := range []string{"/proc/self/net/tcp", "/proc/self/net/tcp6"} {
		raw, err := os.ReadFile(table)
		if err != nil {
			continue
		}
		ok = true
		for _, line := range strings.Split(string(raw), "\n") {
			// sl local_address rem_address st tx:rx tr:when retrnsmt uid timeout inode ...
			f := strings.Fields(line)
			if len(f) < 10 || f[3] != "0A" || !inodes[f[9]] { // 0A = TCP_LISTEN
				continue
			}
			port, err := strconv.ParseUint(f[1][strings.LastIndex(f[1], ":")+1:], 16, 16)
			if err != nil {
				continue
			}
			ports[int(port)] = true
		}
	}
	return ports, ok
}

func openedPorts(before, after map[int]bool) []int {
	var out []int
	for p := range after {
		if !before[p] {
			out = append(out, p)
		}
	}
	return out
}

func portOf(t *testing.T, addr string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(addr)
	require.NoError(t, err)
	n, err := strconv.Atoi(p)
	require.NoError(t, err)
	return n
}

func waitListening(t *testing.T, addr string) {
	t.Helper()
	require.Eventually(t, func() bool {
		c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err != nil {
			return false
		}
		_ = c.Close()
		return true
	}, 5*time.Second, 20*time.Millisecond, "nothing listening on %s", addr)
}

func assertNotListening(t *testing.T, addr string) {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err == nil {
		_ = c.Close()
	}
	assert.Error(t, err, "%s must not be serving", addr)
}

func httpGetBody(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url) //nolint:noctx // loopback test request
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(raw)
}

func httpPostJSON(t *testing.T, url, body string) int {
	t.Helper()
	resp, err := http.Post(url, "application/json", bytes.NewBufferString(body)) //nolint:noctx // loopback test request
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

// canListen reports whether addr can be bound right now (nothing holds it).
func canListen(addr string) bool {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// runUntilError runs srv.Run and returns its error; Run must fail on its own
// within the deadline (startup failure), never by cancellation.
func runUntilError(t *testing.T, srv *httpapi.Server, within time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()
	select {
	case err := <-done:
		require.Error(t, err)
		return err
	case <-time.After(within):
		t.Fatalf("Run did not fail within %s", within)
		return nil
	}
}

// startRun runs srv.Run in the background and returns its result channel plus
// a stop func that cancels it and waits for a clean return.
func startRun(t *testing.T, srv *httpapi.Server) (done <-chan error, stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan error, 1)
	go func() { ch <- srv.Run(ctx) }()
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case err := <-ch:
			assert.NoError(t, err)
		case <-time.After(15 * time.Second):
			t.Error("Run did not return after cancel")
		}
	}
	t.Cleanup(stop)
	return ch, stop
}

// With dev_console.bind unset Run opens exactly today's listeners: the main
// one, plus the portal when that module is enabled. No extra port.
func TestRun_DevConsoleUnsetOpensNoExtraListener(t *testing.T) {
	before, ok := ownListeningTCPPorts()
	if !ok {
		t.Skip("listening-socket enumeration needs /proc (Linux)")
	}
	cfg, mainAddr, portalAddr := runConfig(t)
	require.NoError(t, cfg.Validate())
	require.Equal(t, "", cfg.DevConsoleAddress())

	want := []int{portOf(t, mainAddr)}
	_, stop := startRun(t, devConsoleServer(t, cfg))
	waitListening(t, mainAddr)
	if portalEnabled(t) {
		want = append(want, portOf(t, portalAddr))
		waitListening(t, portalAddr)
	}

	during, _ := ownListeningTCPPorts()
	assert.ElementsMatch(t, want, openedPorts(before, during))

	status, body := httpGetBody(t, "http://"+mainAddr+"/")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, embeddedIndex(t, webui.Dist, "dist/index.html"), body)

	stop()
	assertNotListening(t, mainAddr)
}

// Control for the test above (the enumeration does see a DEV listener) and the
// end-to-end path: DEV serves distnext, main keeps serving dist, both share
// the API, and both stop on shutdown.
func TestRun_DevConsoleBindServesSecondListener(t *testing.T) {
	before, enumerable := ownListeningTCPPorts()
	cfg, mainAddr, portalAddr := runConfig(t)
	devAddr, devPort := freeLoopbackAddr(t)
	cfg.DevConsole.Bind = devAddr
	require.NoError(t, cfg.Validate())

	want := []int{portOf(t, mainAddr), devPort}
	_, stop := startRun(t, devConsoleServer(t, cfg))
	waitListening(t, mainAddr)
	waitListening(t, devAddr)
	if portalEnabled(t) {
		want = append(want, portOf(t, portalAddr))
		waitListening(t, portalAddr)
	}
	if enumerable {
		during, _ := ownListeningTCPPorts()
		assert.ElementsMatch(t, want, openedPorts(before, during))
	}

	status, body := httpGetBody(t, "http://"+devAddr+"/configuration/scenarios")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, embeddedIndex(t, webui.DistNext, "distnext/index.html"), body)

	status, body = httpGetBody(t, "http://"+mainAddr+"/")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, embeddedIndex(t, webui.Dist, "dist/index.html"), body)

	status, body = httpGetBody(t, "http://"+devAddr+"/readyz")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, `"status":"ready"`)

	// One router behind both listeners. The order matters: the DEV side has
	// loaded its engagement state before the main side writes, so a second
	// router (second hub, second in-memory Manager) on the DEV listener would
	// answer the last GET from a stale cache.
	require.Equal(t, http.StatusCreated,
		httpPostJSON(t, "http://"+devAddr+"/api/v1/mgmt/engagements", `{"name":"over tcp"}`))
	status, body = httpGetBody(t, "http://"+mainAddr+"/api/v1/mgmt/engagements")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, "over tcp")

	require.Equal(t, http.StatusCreated,
		httpPostJSON(t, "http://"+mainAddr+"/api/v1/mgmt/engagements", `{"name":"via main tcp"}`))
	status, body = httpGetBody(t, "http://"+devAddr+"/api/v1/mgmt/engagements")
	assert.Equal(t, http.StatusOK, status)
	assert.Contains(t, body, "via main tcp", "DEV listener must serve the main listener's router")
	assert.Contains(t, body, "over tcp")

	stop()
	assertNotListening(t, devAddr)
	assertNotListening(t, mainAddr)
}

// A DEV port that cannot be bound fails startup: Run returns the listen error
// and never starts the main listener (no log-and-continue).
func TestRun_DevConsoleListenFailureAbortsStartup(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = occupied.Close() }()

	before, enumerable := ownListeningTCPPorts()
	cfg, mainAddr, portalAddr := runConfig(t)
	cfg.DevConsole.Bind = occupied.Addr().String()
	require.NoError(t, cfg.Validate())
	srv := devConsoleServer(t, cfg)

	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { done <- srv.Run(ctx) }()

	select {
	case err := <-done:
		require.Error(t, err)
		assert.Contains(t, err.Error(), "dev console listen")
		assert.Contains(t, err.Error(), occupied.Addr().String())
	case <-time.After(time.Second):
		t.Fatal("Run did not fail within one second of a DEV listen failure")
	}

	assertNotListening(t, mainAddr)
	assertNotListening(t, portalAddr)
	if enumerable {
		after, _ := ownListeningTCPPorts()
		assert.Empty(t, openedPorts(before, after), "a failed start must leave no listener behind")
	}
}

// When the main listener cannot bind, Run returns the main listen error and
// does not leave the already bound DEV listener serving.
func TestRun_MainListenFailureClosesDevConsoleListener(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = occupied.Close() }()
	mainAddr := occupied.Addr().String()

	cfg := teamConfig(t)
	cfg.Server.Port = portOf(t, mainAddr)
	devAddr, _ := freeLoopbackAddr(t)
	cfg.DevConsole.Bind = devAddr
	require.NoError(t, cfg.Validate())

	// No modules enabled: Run does not shut the portal listener down on this
	// path, so it is kept out of the test process.
	t.Setenv("KCADDY_ROOT", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv := httpapi.NewWithManifest(cfg, zap.NewNop(), &framework.Manifest{})

	err = runUntilError(t, srv, 5*time.Second)
	assert.Contains(t, err.Error(), "http server")
	assert.Contains(t, err.Error(), mainAddr)
	assert.NotContains(t, err.Error(), "dev console")

	require.Eventually(t, func() bool { return canListen(devAddr) }, 2*time.Second, 10*time.Millisecond,
		"DEV console listener on %s must be closed after a failed start", devAddr)
}

// Post-bind check wiring: with a loopback server.host the DEV listener may only
// end up on a loopback address. Validate forbids this pairing, so the config
// is built by hand to stage what a "localhost" resolving to a non-loopback
// address would produce: Run must fail and close the listener it just bound.
func TestRun_DevConsoleNonLoopbackBoundAddrAbortsStartup(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("binds a wildcard address for an instant; kept to Linux")
	}
	cfg, mainAddr, portalAddr := runConfig(t)
	_, devPort := freeLoopbackAddr(t)
	cfg.DevConsole.Bind = net.JoinHostPort("0.0.0.0", strconv.Itoa(devPort)) // deliberately not validated
	require.Error(t, cfg.Validate())
	srv := devConsoleServer(t, cfg)

	err := runUntilError(t, srv, time.Second)
	assert.Contains(t, err.Error(), "dev console listen")
	assert.Contains(t, err.Error(), "non-loopback")
	assert.Contains(t, err.Error(), "server.host")

	assertNotListening(t, mainAddr)
	assertNotListening(t, portalAddr)
	assert.True(t, canListen(net.JoinHostPort("127.0.0.1", strconv.Itoa(devPort))),
		"the rejected DEV listener must be closed")
}
