// Package control serves kcaddyd local control over UDS (caddyd.sock).
// Distinct from kcaddy-agent's agent.sock. Does not import agentcli.
package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/uds"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyops"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyproc"
	"github.com/3a9f6a8896/kcaddy2/app/services/procmetrics"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// SocketName is the Caddy daemon control socket under $XDG_RUNTIME_DIR/kcaddy.
// Distinct from agentcli's agent.sock.
const SocketName = "caddyd.sock"

// Version reported on status surfaces; overridable at build time.
var Version = "v0.1.0"

const shutdownTimeout = 5 * time.Second

// Builder abstracts caddycompile.Build for tests.
type Builder func(opts caddycompile.Options) (*caddycompile.Result, error)

// Proc abstracts caddyproc.Manager for tests.
type Proc interface {
	Start(ctx context.Context, configPath string) error
	Reload(ctx context.Context, configPath string) error
	Stop(grace time.Duration) error
	Status() caddyproc.Status
}

// Daemon owns config path, build+reload orchestration, and process status.
type Daemon struct {
	mu sync.Mutex

	ConfigPath string
	CaddyBin   string
	Build      Builder
	Proc       Proc
	// Ops is optional caddyops SQLite store (nil-safe; tests may omit).
	Ops *caddyops.Store
	// OpsDaemonID is the DaemonInstance row for BuildRun linkage (optional).
	OpsDaemonID string
	// ProcMetrics samples /proc for GET /local/v1/processes (nil → procmetrics.New()).
	ProcMetrics *procmetrics.Reader

	lastReloadAt  time.Time
	lastReloadOK  bool
	lastError     string
	configSHA256  string
	caddyfilePath string
	state         string // starting|running|degraded|stopped
}

// NewDaemon wires real caddycompile + caddyproc for production.
func NewDaemon(configPath, caddyBin string) (*Daemon, error) {
	if configPath == "" {
		return nil, fmt.Errorf("config path required")
	}
	absCfg, err := filepath.Abs(configPath)
	if err != nil {
		return nil, err
	}
	m, err := caddyproc.NewFromPath(caddyBin)
	if err != nil {
		return nil, err
	}
	return &Daemon{
		ConfigPath: absCfg,
		CaddyBin:   m.Binary(),
		Build:      caddycompile.Build,
		Proc:       m,
		state:      "stopped",
	}, nil
}

// Start builds then starts the caddy child.
// Always force-rebuild so a new kcaddyd binary's embedded templates replace a
// stale Caddyfile left on a persistent volume (yaml hash alone is insufficient).
func (d *Daemon) Start(ctx context.Context) error {
	d.mu.Lock()
	d.state = "starting"
	d.mu.Unlock()

	built, err := d.build(true)
	if err != nil {
		d.setErr(err)
		return err
	}
	if err := d.Proc.Start(ctx, built.caddyfilePath); err != nil {
		d.setErr(err)
		return err
	}
	d.mu.Lock()
	d.caddyfilePath = built.caddyfilePath
	d.configSHA256 = built.hash
	d.state = "running"
	d.lastError = ""
	d.mu.Unlock()
	return nil
}

// Reload validates+builds then caddy reload. On failure prior Caddy config stays active.
func (d *Daemon) Reload(ctx context.Context, force bool) (*ReloadResponse, error) {
	started := time.Now()
	built, err := d.build(force)
	if err != nil {
		d.recordReload(false, err)
		return &ReloadResponse{
			OK: false, DurationMs: time.Since(started).Milliseconds(),
			ErrorSummary: operatorSafe(err), ConfigSHA256: built.hash,
		}, err
	}

	st := d.Proc.Status()
	if !st.Running {
		// Detach from the HTTP/request ctx: caddyproc.Start uses CommandContext, so a
		// cancelled request would SIGKILL the child as soon as reload returns.
		startCtx := context.WithoutCancel(ctx)
		if startErr := d.Proc.Start(startCtx, built.caddyfilePath); startErr != nil {
			d.recordReload(false, startErr)
			return &ReloadResponse{
				OK: false, DurationMs: time.Since(started).Milliseconds(),
				ErrorSummary: operatorSafe(startErr), ConfigSHA256: built.hash,
			}, startErr
		}
		d.mu.Lock()
		d.caddyfilePath = built.caddyfilePath
		d.configSHA256 = built.hash
		d.state = "running"
		d.mu.Unlock()
		d.recordReload(true, nil)
		resp := &ReloadResponse{
			OK: true, Rebuilt: true, DurationMs: time.Since(started).Milliseconds(),
			ConfigSHA256: built.hash,
		}
		d.persistSuccessfulReload(ctx, force, built, resp)
		return resp, nil
	}

	if err := d.Proc.Reload(ctx, built.caddyfilePath); err != nil {
		// Prior config remains serving (caddyproc/caddy semantics).
		d.mu.Lock()
		d.state = "degraded"
		d.mu.Unlock()
		d.recordReload(false, err)
		return &ReloadResponse{
			OK: false, DurationMs: time.Since(started).Milliseconds(),
			ErrorSummary: operatorSafe(err), ConfigSHA256: built.hash,
		}, err
	}

	d.mu.Lock()
	d.caddyfilePath = built.caddyfilePath
	d.configSHA256 = built.hash
	d.state = "running"
	d.mu.Unlock()
	d.recordReload(true, nil)
	resp := &ReloadResponse{
		OK: true, Rebuilt: !built.skipped, Skipped: built.skipped,
		DurationMs:   time.Since(started).Milliseconds(),
		ConfigSHA256: built.hash,
	}
	d.persistSuccessfulReload(ctx, force, built, resp)
	return resp, nil
}

type buildOutcome struct {
	caddyfilePath string
	hash          string
	outputRoot    string
	issueCount    int
	skipped       bool
}

func (d *Daemon) build(force bool) (buildOutcome, error) {
	var out buildOutcome
	if d.Build == nil {
		return out, fmt.Errorf("build function not configured")
	}
	res, err := d.Build(caddycompile.Options{ConfigPath: d.ConfigPath, Force: force})
	if err != nil {
		return out, err
	}
	if res == nil {
		return out, fmt.Errorf("build returned nil result")
	}
	out.hash = res.ConfigHash
	out.outputRoot = res.OutputRoot
	out.issueCount = len(res.Issues)
	out.skipped = res.Skipped
	if !res.Valid || len(res.Issues) > 0 {
		return out, fmt.Errorf("config invalid (%d issues)", len(res.Issues))
	}
	out.caddyfilePath = filepath.Join(res.OutputRoot, "Caddyfile")
	return out, nil
}

func (d *Daemon) persistSuccessfulReload(ctx context.Context, force bool, built buildOutcome, resp *ReloadResponse) {
	if d == nil || d.Ops == nil || resp == nil {
		return
	}
	_ = d.Ops.RecordSuccessfulReload(ctx, caddyops.SuccessfulReload{
		DaemonID:   d.OpsDaemonID,
		Force:      force,
		ConfigHash: built.hash,
		OutputRoot: built.outputRoot,
		IssueCount: built.issueCount,
		DurationMs: resp.DurationMs,
		Rebuilt:    resp.Rebuilt,
		Skipped:    resp.Skipped,
		Trigger:    "ctl",
		BuildStart: time.Now().UTC().Add(-time.Duration(resp.DurationMs) * time.Millisecond),
	})
}

func (d *Daemon) recordReload(ok bool, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lastReloadAt = time.Now()
	d.lastReloadOK = ok
	if err != nil {
		d.lastError = operatorSafe(err)
	} else {
		d.lastError = ""
	}
}

func (d *Daemon) setErr(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state = "degraded"
	d.lastError = operatorSafe(err)
}

// StatusResponse is the control-plane status payload (expand-schema).
type StatusResponse struct {
	State          string `json:"state"`
	CaddyPID       int    `json:"caddy_pid"`
	ConfigPath     string `json:"config_path"`
	KcaddydPID     int    `json:"kcaddyd_pid"`
	CaddyfilePath  string `json:"caddyfile_path"`
	ConfigSHA256   string `json:"config_sha256"`
	LastReloadAt   string `json:"last_reload_at,omitempty"`
	LastReloadOK   *bool  `json:"last_reload_ok,omitempty"`
	LastError      string `json:"last_error,omitempty"`
	KcaddydVersion string `json:"kcaddyd_version"`
	UDSPath        string `json:"uds_path"`
	StdoutTail     string `json:"stdout_tail,omitempty"`
	StderrTail     string `json:"stderr_tail,omitempty"`
}

// ReloadResponse is returned by POST reload.
type ReloadResponse struct {
	OK           bool   `json:"ok"`
	Rebuilt      bool   `json:"rebuilt,omitempty"`
	Skipped      bool   `json:"skipped_unchanged,omitempty"`
	DurationMs   int64  `json:"duration_ms"`
	ConfigSHA256 string `json:"config_sha256,omitempty"`
	ErrorSummary string `json:"error_summary,omitempty"`
}

// EffectiveConfigResponse is path+hash only by default (no full body).
type EffectiveConfigResponse struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
	Mtime     string `json:"mtime,omitempty"`
}

// Status builds StatusResponse.
func (d *Daemon) Status(udsPath string) StatusResponse {
	d.mu.Lock()
	defer d.mu.Unlock()
	st := StatusResponse{
		State:          d.state,
		ConfigPath:     d.ConfigPath,
		KcaddydPID:     os.Getpid(),
		CaddyfilePath:  d.caddyfilePath,
		ConfigSHA256:   d.configSHA256,
		LastError:      d.lastError,
		KcaddydVersion: Version,
		UDSPath:        udsPath,
	}
	if !d.lastReloadAt.IsZero() {
		st.LastReloadAt = d.lastReloadAt.UTC().Format(time.RFC3339Nano)
		ok := d.lastReloadOK
		st.LastReloadOK = &ok
	}
	if d.Proc != nil {
		ps := d.Proc.Status()
		st.StdoutTail = ps.StdoutTail
		st.StderrTail = ps.StderrTail
		if ps.Running {
			st.CaddyPID = ps.PID
			if st.State == "stopped" {
				st.State = "running"
			}
		} else if st.State == "running" || st.State == "starting" {
			// Child dead: downgrade snapshot (and persist) so CLI does not show
			// state=running with caddy_pid=0.
			if d.lastError != "" {
				d.state = "degraded"
			} else {
				d.state = "stopped"
			}
			st.State = d.state
		}
	}
	return st
}

// EffectiveConfig returns path+hash for the published Caddyfile (no body).
func (d *Daemon) EffectiveConfig() (*EffectiveConfigResponse, error) {
	d.mu.Lock()
	path := d.caddyfilePath
	d.mu.Unlock()
	if path == "" {
		return nil, fmt.Errorf("no effective config yet")
	}
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return &EffectiveConfigResponse{
		Path:      path,
		SHA256:    hex.EncodeToString(sum[:]),
		SizeBytes: fi.Size(),
		Mtime:     fi.ModTime().UTC().Format(time.RFC3339Nano),
	}, nil
}

// Stop stops the caddy child.
func (d *Daemon) Stop(grace time.Duration) error {
	if d.Proc == nil {
		return nil
	}
	err := d.Proc.Stop(grace)
	d.mu.Lock()
	d.state = "stopped"
	d.mu.Unlock()
	return err
}

// Restart stops the caddy child then starts it again (kcaddyd itself is never killed).
func (d *Daemon) Restart(ctx context.Context, grace time.Duration) (*ReloadResponse, error) {
	started := time.Now()
	if err := d.Stop(grace); err != nil {
		return &ReloadResponse{
			OK:           false,
			DurationMs:   time.Since(started).Milliseconds(),
			ErrorSummary: operatorSafe(err),
		}, err
	}
	if err := d.Start(ctx); err != nil {
		d.mu.Lock()
		hash := d.configSHA256
		d.mu.Unlock()
		return &ReloadResponse{
			OK:           false,
			DurationMs:   time.Since(started).Milliseconds(),
			ConfigSHA256: hash,
			ErrorSummary: operatorSafe(err),
		}, err
	}
	d.mu.Lock()
	hash := d.configSHA256
	d.mu.Unlock()
	return &ReloadResponse{
		OK:           true,
		Rebuilt:      true,
		DurationMs:   time.Since(started).Milliseconds(),
		ConfigSHA256: hash,
	}, nil
}

// ProcessInfo is one entry in GET /local/v1/processes.
type ProcessInfo struct {
	Name             string  `json:"name"`
	PID              int     `json:"pid"`
	PPID             int     `json:"ppid,omitempty"`
	Running          bool    `json:"running"`
	State            string  `json:"state,omitempty"`
	CPUPercent       float64 `json:"cpu_percent,omitempty"`
	MemoryRSSBytes   int64   `json:"memory_rss_bytes,omitempty"`
	Threads          int     `json:"threads,omitempty"`
	StartedAt        string  `json:"started_at,omitempty"`
	ConfigPath       string  `json:"config_path,omitempty"`
	MetricsAvailable bool    `json:"metrics_available,omitempty"`
	MetricsWarning   string  `json:"metrics_warning,omitempty"`
}

// ProcessList is the GET /local/v1/processes payload.
type ProcessList struct {
	KcaddydReachable bool          `json:"kcaddyd_reachable"`
	MetricsAvailable bool          `json:"metrics_available"`
	MetricsWarning   string        `json:"metrics_warning,omitempty"`
	Data             []ProcessInfo `json:"data"`
}

// Processes returns kcaddyd (self) and caddy (child) with /proc metrics when readable.
func (d *Daemon) Processes() ProcessList {
	reader := d.procMetricsReader()

	kpid := os.Getpid()
	kEntry := ProcessInfo{
		Name:       "kcaddyd",
		PID:        kpid,
		Running:    true,
		ConfigPath: d.ConfigPath,
	}
	km, kerr := reader.Sample(kpid)
	d.applyProcMetrics(&kEntry, km, kerr)

	var caddyPID int
	caddyRunning := false
	caddyConfig := ""
	if d.Proc != nil {
		st := d.Proc.Status()
		caddyRunning = st.Running
		caddyPID = st.PID
		caddyConfig = st.ConfigPath
	}
	cEntry := ProcessInfo{
		Name:       "caddy",
		PID:        caddyPID,
		Running:    caddyRunning,
		ConfigPath: caddyConfig,
	}
	if caddyPID > 0 {
		cm, cerr := reader.Sample(caddyPID)
		d.applyProcMetrics(&cEntry, cm, cerr)
	}

	out := ProcessList{
		KcaddydReachable: true,
		MetricsAvailable: true,
		Data:             []ProcessInfo{kEntry, cEntry},
	}
	for i := range out.Data {
		if out.Data[i].PID > 0 && !out.Data[i].MetricsAvailable && out.Data[i].MetricsWarning != "" {
			out.MetricsAvailable = false
			if out.MetricsWarning == "" {
				out.MetricsWarning = out.Data[i].MetricsWarning
			}
		}
	}
	return out
}

func (d *Daemon) procMetricsReader() *procmetrics.Reader {
	if d != nil && d.ProcMetrics != nil {
		return d.ProcMetrics
	}
	return procmetrics.New()
}

func (d *Daemon) applyProcMetrics(entry *ProcessInfo, m procmetrics.Metrics, err error) {
	if entry == nil {
		return
	}
	if err != nil {
		entry.MetricsAvailable = false
		var unavail *procmetrics.UnavailableError
		if errors.As(err, &unavail) {
			entry.MetricsWarning = unavail.Reason
		} else {
			entry.MetricsWarning = operatorSafe(err)
		}
		return
	}
	entry.MetricsAvailable = true
	entry.PPID = m.PPID
	entry.State = m.State
	entry.CPUPercent = m.CPUPercent
	entry.MemoryRSSBytes = m.MemoryRSSBytes
	entry.Threads = m.Threads
	if !m.StartedAt.IsZero() {
		entry.StartedAt = m.StartedAt.UTC().Format(time.RFC3339Nano)
	}
}

func operatorSafe(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if len(s) > 512 {
		return s[:512]
	}
	return s
}

// Server is the HTTP-over-UDS control listener for kcaddyd.
type Server struct {
	daemon *Daemon
	http   *http.Server
	logger *zap.Logger
	path   string
}

// NewServer builds the control server for daemon.
func NewServer(daemon *Daemon, logger *zap.Logger) *Server {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &Server{daemon: daemon, logger: logger}
	s.http = &http.Server{
		Handler:           s.router(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s
}

func (s *Server) router() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Route("/local/v1", func(r chi.Router) {
		r.Get("/status", s.handleStatus)
		r.Post("/reload", s.handleReload)
		r.Post("/stop", s.handleStop)
		r.Post("/start", s.handleStart)
		r.Post("/restart", s.handleRestart)
		r.Get("/processes", s.handleProcesses)
		r.Get("/effective-config", s.handleEffectiveConfig)
	})
	return r
}

// ResolveSocketPath returns $XDG_RUNTIME_DIR/kcaddy/caddyd.sock.
func ResolveSocketPath() (string, error) {
	return uds.ResolvePath(SocketName)
}

// Serve binds caddyd.sock and serves until ctx cancel.
func (s *Server) Serve(ctx context.Context, enforcePeerUID bool) error {
	path, err := ResolveSocketPath()
	if err != nil {
		return err
	}
	s.path = path

	ln, err := uds.Listen(path)
	if err != nil {
		return err
	}
	var guarded net.Listener = ln
	if enforcePeerUID {
		guarded = uds.WrapPeerCred(ln, zapAdapt{l: s.logger})
	} else if !uds.PeerCredSupported {
		s.logger.Warn("SO_PEERCRED unavailable; relying on socket mode only")
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("caddyd control listening", zap.String("path", path))
		if err := s.http.Serve(guarded); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("caddyd control server: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := s.http.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("caddyd control shutdown: %w", err)
	}
	return nil
}

type zapAdapt struct{ l *zap.Logger }

func (z zapAdapt) Warn(msg string, err error) {
	z.l.Warn(msg, zap.Error(err))
}

func (s *Server) handleStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.daemon.Status(s.path))
}

func (s *Server) handleReload(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Force bool `json:"force"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	resp, err := s.daemon.Reload(r.Context(), req.Force)
	if err != nil {
		writeJSON(w, http.StatusConflict, resp)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GraceMs int64 `json:"grace_ms"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	grace := time.Duration(req.GraceMs) * time.Millisecond
	if grace <= 0 {
		grace = 5 * time.Second
	}
	if err := s.daemon.Stop(grace); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": operatorSafe(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "stopped"})
}

func (s *Server) handleEffectiveConfig(w http.ResponseWriter, _ *http.Request) {
	resp, err := s.daemon.EffectiveConfig()
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": operatorSafe(err)})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	err := s.daemon.Start(r.Context())
	if err != nil {
		writeJSON(w, http.StatusConflict, &ReloadResponse{
			OK:           false,
			DurationMs:   time.Since(started).Milliseconds(),
			ConfigSHA256: dMuHash(s.daemon),
			ErrorSummary: operatorSafe(err),
		})
		return
	}
	writeJSON(w, http.StatusOK, &ReloadResponse{
		OK:           true,
		Rebuilt:      true,
		DurationMs:   time.Since(started).Milliseconds(),
		ConfigSHA256: dMuHash(s.daemon),
	})
}

func dMuHash(d *Daemon) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.configSHA256
}

func (s *Server) handleRestart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GraceMs int64 `json:"grace_ms"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	grace := time.Duration(req.GraceMs) * time.Millisecond
	if grace <= 0 {
		grace = 5 * time.Second
	}
	resp, err := s.daemon.Restart(r.Context(), grace)
	if err != nil {
		writeJSON(w, http.StatusConflict, resp)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleProcesses(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.daemon.Processes())
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
