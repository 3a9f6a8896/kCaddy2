// Package engagement owns mgmt Engagements: a named workspace with its own
// kcaddy.yaml and at most one kcaddyd process (spawned by mgmt or attached).
// A kcaddyd process belongs to at most one engagement.
package engagement

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/caddydclient"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmt"
)

// DefaultID is the engagement created on first start; it owns the legacy /config/* routes.
const DefaultID = "default"

const (
	ModeSpawned  = "spawned"
	ModeAttached = "attached"

	maxNameLen    = 80
	maxSocketPath = 100 // sun_path is 108 bytes on Linux
	spawnWait     = 15 * time.Second
	killWait      = 5 * time.Second
)

var (
	ErrNotFound       = errors.New("engagement: not found")
	ErrInvalidName    = errors.New("engagement: name must be 1-80 printable characters")
	ErrHasProcess     = errors.New("engagement: already has a process")
	ErrNoProcess      = errors.New("engagement: no process connected")
	ErrSocketTaken    = errors.New("engagement: daemon already connected to another engagement")
	ErrConfigMismatch = errors.New("engagement: daemon runs a different config than this engagement")
	ErrUnreachable    = errors.New("engagement: daemon not reachable on socket")
	ErrSocketPath     = errors.New("engagement: invalid socket path")
	ErrSpawnFailed    = errors.New("engagement: spawn failed")
)

// Process is the persisted link between an engagement and one kcaddyd.
type Process struct {
	Mode       string    `json:"mode"`
	SocketPath string    `json:"socket_path"` // "" = default caddyd.sock
	PID        int       `json:"pid,omitempty"`
	StartedAt  time.Time `json:"started_at"`
}

// Engagement is one persisted record.
type Engagement struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	ConfigPath string    `json:"config_path"`
	Process    *Process  `json:"process"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ProcessView is the live state of an engagement's process.
type ProcessView struct {
	Process
	State      string `json:"state"` // running|starting|stopped|degraded|unreachable
	Reachable  bool   `json:"reachable"`
	KcaddydPID int    `json:"kcaddyd_pid,omitempty"`
	CaddyPID   int    `json:"caddy_pid,omitempty"`
	ConfigSHA  string `json:"config_sha256,omitempty"`
}

// View is the API shape of an engagement.
type View struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	ConfigPath string       `json:"config_path"`
	Process    *ProcessView `json:"process"`
	CreatedAt  time.Time    `json:"created_at"`
	UpdatedAt  time.Time    `json:"updated_at"`
}

// Options configures a Manager.
type Options struct {
	StatePath      string // engagements.json
	DefaultConfig  string // kcaddy.yaml of the default engagement
	EngagementsDir string // per-engagement config + logs live under <dir>/<id>/
	RunDir         string // per-engagement runtime (socket) dirs live under <dir>/<id>/
	Executable     string // binary used for spawn; defaults to os.Executable()
	Now            func() time.Time
}

// Manager serializes engagement lifecycle operations.
type Manager struct {
	opts Options

	mu    sync.Mutex // guards items + file
	items []Engagement
	locks map[string]*sync.Mutex // per-engagement lifecycle
}

// NewManager loads (or initializes) the store and ensures the default engagement.
func NewManager(opts Options) (*Manager, error) {
	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Now().UTC() }
	}
	if opts.Executable == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		opts.Executable = exe
	}
	m := &Manager{opts: opts, locks: map[string]*sync.Mutex{}}
	if err := m.load(); err != nil {
		return nil, err
	}
	// The default engagement always tracks the live redirector config path.
	for i := range m.items {
		if m.items[i].ID == DefaultID {
			m.items[i].ConfigPath = opts.DefaultConfig
		}
	}
	if _, ok := m.find(DefaultID); !ok {
		now := opts.Now()
		m.items = append([]Engagement{{
			ID: DefaultID, Name: "Default", ConfigPath: opts.DefaultConfig, CreatedAt: now, UpdatedAt: now,
		}}, m.items...)
		if err := m.saveLocked(); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func (m *Manager) load() error {
	data, err := os.ReadFile(m.opts.StatePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var doc struct {
		Engagements []Engagement `json:"engagements"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("engagement: parse %s: %w", m.opts.StatePath, err)
	}
	m.items = doc.Engagements
	return nil
}

func (m *Manager) saveLocked() error {
	data, err := json.MarshalIndent(map[string]any{"engagements": m.items}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.opts.StatePath), 0o700); err != nil {
		return err
	}
	tmp := m.opts.StatePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.opts.StatePath)
}

func (m *Manager) find(id string) (Engagement, bool) {
	for _, e := range m.items {
		if e.ID == id {
			return e, true
		}
	}
	return Engagement{}, false
}

func (m *Manager) lifecycle(id string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.locks[id]
	if !ok {
		l = &sync.Mutex{}
		m.locks[id] = l
	}
	return l
}

func (m *Manager) get(id string) (Engagement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.find(id)
	if !ok {
		return Engagement{}, ErrNotFound
	}
	return e, nil
}

func (m *Manager) update(id string, fn func(*Engagement)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == id {
			fn(&m.items[i])
			m.items[i].UpdatedAt = m.opts.Now()
			return m.saveLocked()
		}
	}
	return ErrNotFound
}

func normalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxNameLen {
		return "", ErrInvalidName
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", ErrInvalidName
		}
	}
	return name, nil
}

// List returns all engagements with live process state.
func (m *Manager) List(ctx context.Context) []View {
	m.mu.Lock()
	ids := make([]string, 0, len(m.items))
	for _, e := range m.items {
		ids = append(ids, e.ID)
	}
	m.mu.Unlock()
	out := make([]View, 0, len(ids))
	for _, id := range ids {
		if v, err := m.Get(ctx, id); err == nil {
			out = append(out, v)
		}
	}
	return out
}

// Get returns one engagement; the default engagement lazily adopts a daemon on the default socket.
func (m *Manager) Get(ctx context.Context, id string) (View, error) {
	e, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	if e.Process == nil && id == DefaultID {
		m.adoptDefault(ctx, e)
		e, _ = m.get(id)
	}
	return m.view(ctx, e), nil
}

func (m *Manager) adoptDefault(ctx context.Context, e Engagement) {
	st, err := statusOf(ctx, "")
	if err != nil || !samePath(st.ConfigPath, e.ConfigPath) {
		return
	}
	if m.socketTaken(ctx, e.ID, "", st) {
		return
	}
	_ = m.update(e.ID, func(x *Engagement) {
		x.Process = &Process{Mode: ModeAttached, PID: st.KcaddydPID, StartedAt: m.opts.Now()}
	})
}

func (m *Manager) view(ctx context.Context, e Engagement) View {
	v := View{ID: e.ID, Name: e.Name, ConfigPath: e.ConfigPath, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt}
	if e.Process == nil {
		return v
	}
	pv := &ProcessView{Process: *e.Process, State: "unreachable"}
	if st, err := statusOf(ctx, e.Process.SocketPath); err == nil {
		pv.Reachable = true
		pv.State = strings.ToLower(st.State)
		pv.KcaddydPID, pv.CaddyPID, pv.ConfigSHA = st.KcaddydPID, st.CaddyPID, st.ConfigSHA256
	}
	v.Process = pv
	return v
}

// Create adds an engagement with its own empty kcaddy.yaml.
func (m *Manager) Create(name string) (Engagement, error) {
	name, err := normalizeName(name)
	if err != nil {
		return Engagement{}, err
	}
	id, err := newID()
	if err != nil {
		return Engagement{}, err
	}
	dir := filepath.Join(m.opts.EngagementsDir, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Engagement{}, err
	}
	cfg := filepath.Join(dir, "kcaddy.yaml")
	seed := fmt.Sprintf("# Engagement %q — own kcaddy.yaml.\npaths:\n  root: %q\n", name, dir)
	if err := os.WriteFile(cfg, []byte(seed), 0o600); err != nil {
		return Engagement{}, err
	}
	now := m.opts.Now()
	e := Engagement{ID: id, Name: name, ConfigPath: cfg, CreatedAt: now, UpdatedAt: now}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items = append(m.items, e)
	return e, m.saveLocked()
}

// Rename changes an engagement name.
func (m *Manager) Rename(id, name string) (Engagement, error) {
	name, err := normalizeName(name)
	if err != nil {
		return Engagement{}, err
	}
	if err := m.update(id, func(e *Engagement) { e.Name = name }); err != nil {
		return Engagement{}, err
	}
	return m.get(id)
}

// Client returns a daemon client for the engagement's process, or a nil interface when none is connected.
func (m *Manager) Client(id string) (mgmt.CaddyDaemon, Engagement, error) {
	e, err := m.get(id)
	if err != nil {
		return nil, e, err
	}
	if e.Process == nil {
		return nil, e, nil
	}
	return &caddydclient.Client{SocketPath: e.Process.SocketPath}, e, nil
}

// Config returns an engagement's kcaddy.yaml path.
func (m *Manager) Config(id string) (string, error) {
	e, err := m.get(id)
	return e.ConfigPath, err
}

// hexIDRE matches the 8 lowercase hex characters of a non-default engagement id.
var hexIDRE = regexp.MustCompile(`^[0-9a-f]{8}$`)

// Dir returns the scenario store directory of an engagement, always inside
// EngagementsDir. The id must be "default" or match ^[0-9a-f]{8}$ and must
// exist. A non-default engagement's store dir is <EngagementsDir>/<id>. The
// default engagement's is <EngagementsDir>/default-<h>, where <h> is the first
// 8 hex characters of the sha256 of the absolute, cleaned ConfigPath (so two
// different default configs get two different dirs, and the dir stays inside
// EngagementsDir even though the default ConfigPath does not).
func (m *Manager) Dir(id string) (string, error) {
	if id != DefaultID && !hexIDRE.MatchString(id) {
		return "", ErrNotFound
	}
	e, err := m.get(id)
	if err != nil {
		return "", err
	}
	var dir string
	if id == DefaultID {
		abs, err := filepath.Abs(e.ConfigPath)
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256([]byte(filepath.Clean(abs)))
		dir = filepath.Join(m.opts.EngagementsDir, "default-"+hex.EncodeToString(sum[:])[:8])
	} else {
		dir = filepath.Join(m.opts.EngagementsDir, id)
	}
	rel, err := filepath.Rel(m.opts.EngagementsDir, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("engagement: store dir %q escapes EngagementsDir", dir)
	}
	return dir, nil
}

// Attach connects an already-running kcaddyd (socket path) to an engagement.
func (m *Manager) Attach(ctx context.Context, id, socket string) (View, error) {
	l := m.lifecycle(id)
	l.Lock()
	defer l.Unlock()

	e, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	if e.Process != nil {
		if _, err := statusOf(ctx, e.Process.SocketPath); err == nil {
			return View{}, ErrHasProcess
		}
	}
	socket = strings.TrimSpace(socket)
	if socket != "" {
		socket = filepath.Clean(socket)
		if !filepath.IsAbs(socket) || len(socket) > maxSocketPath {
			return View{}, ErrSocketPath
		}
		if r, err := filepath.EvalSymlinks(socket); err == nil {
			socket = r
		}
	}
	st, err := statusOf(ctx, socket)
	if err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	if !samePath(st.ConfigPath, e.ConfigPath) {
		return View{}, ErrConfigMismatch
	}
	if m.socketTaken(ctx, id, socket, st) {
		return View{}, ErrSocketTaken
	}
	if err := m.update(id, func(x *Engagement) {
		x.Process = &Process{Mode: ModeAttached, SocketPath: socket, PID: st.KcaddydPID, StartedAt: m.opts.Now()}
	}); err != nil {
		return View{}, err
	}
	return m.Get(ctx, id)
}

// socketTaken reports whether another engagement already holds this daemon (by socket or kcaddyd pid).
func (m *Manager) socketTaken(ctx context.Context, selfID, socket string, st caddydclient.StatusResponse) bool {
	m.mu.Lock()
	others := make([]Engagement, 0, len(m.items))
	for _, o := range m.items {
		if o.ID != selfID && o.Process != nil {
			others = append(others, o)
		}
	}
	m.mu.Unlock()
	for _, o := range others {
		if o.Process.SocketPath == socket {
			return true
		}
		if ost, err := statusOf(ctx, o.Process.SocketPath); err == nil && st.KcaddydPID > 0 && ost.KcaddydPID == st.KcaddydPID {
			return true
		}
	}
	return false
}

// Spawn runs a new `kcaddy caddy run` for the engagement and links it.
// Spawn runs a new kcaddy daemon. caddyLocation (optional) is a folder or file used to find
// the caddy binary; otherwise PATH, the kcaddy executable's folder, then the cwd are tried.
func (m *Manager) Spawn(ctx context.Context, id, caddyLocation string) (View, error) {
	l := m.lifecycle(id)
	l.Lock()
	defer l.Unlock()

	e, err := m.get(id)
	if err != nil {
		return View{}, err
	}
	if e.Process != nil {
		if _, err := statusOf(ctx, e.Process.SocketPath); err == nil {
			return View{}, ErrHasProcess
		}
	}
	if _, err := os.Stat(e.ConfigPath); err != nil {
		return View{}, fmt.Errorf("%w: config %s: %v", ErrSpawnFailed, e.ConfigPath, err)
	}

	socket, env, err := m.runtimeEnv(e)
	if err != nil {
		return View{}, err
	}
	// The default engagement keeps the ambient runtime dir so it stays on the default socket.
	if id == DefaultID {
		socket, env = "", os.Environ()
	}
	if _, err := statusOf(ctx, socket); err == nil {
		return View{}, ErrHasProcess
	}

	caddyBin, err := findCaddy(caddyLocation, m.opts.Executable)
	if err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrSpawnFailed, err)
	}
	logPath := filepath.Join(filepath.Dir(e.ConfigPath), "kcaddyd.log")
	pid, err := startDetached(m.opts.Executable, []string{"caddy", "run", "--config", e.ConfigPath, "--caddy-bin", caddyBin}, env, logPath)
	if err != nil {
		return View{}, fmt.Errorf("%w: %v", ErrSpawnFailed, err)
	}
	if err := m.update(id, func(x *Engagement) {
		x.Process = &Process{Mode: ModeSpawned, SocketPath: socket, PID: pid, StartedAt: m.opts.Now()}
	}); err != nil {
		_ = m.terminate(pid)
		return View{}, err
	}

	deadline := time.Now().Add(spawnWait)
	for time.Now().Before(deadline) {
		if _, err := statusOf(ctx, socket); err == nil {
			return m.Get(ctx, id)
		}
		if !pidAlive(pid) {
			break
		}
		select {
		case <-ctx.Done():
			return View{}, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	_ = m.terminate(pid)
	_ = m.update(id, func(x *Engagement) { x.Process = nil })
	return View{}, fmt.Errorf("%w: daemon did not come up; see %s", ErrSpawnFailed, logPath)
}

func (m *Manager) runtimeEnv(e Engagement) (socket string, env []string, err error) {
	runtime := filepath.Join(m.opts.RunDir, e.ID)
	if err := os.MkdirAll(runtime, 0o700); err != nil {
		return "", nil, err
	}
	socket = filepath.Join(runtime, "kcaddy", "caddyd.sock")
	if len(socket) > maxSocketPath {
		return "", nil, fmt.Errorf("%w: %s exceeds %d bytes; set a shorter engagement runtime dir", ErrSocketPath, socket, maxSocketPath)
	}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "XDG_RUNTIME_DIR=") {
			env = append(env, kv)
		}
	}
	return socket, append(env, "XDG_RUNTIME_DIR="+runtime), nil
}

// Kill terminates a spawned process; an attached daemon is only detached (mgmt does not own it).
func (m *Manager) Kill(ctx context.Context, id string) (View, string, error) {
	l := m.lifecycle(id)
	l.Lock()
	defer l.Unlock()

	e, err := m.get(id)
	if err != nil {
		return View{}, "", err
	}
	if e.Process == nil {
		return View{}, "", ErrNoProcess
	}
	action := "detached"
	if e.Process.Mode == ModeSpawned {
		action = "killed"
		// Only signal a pid recorded at spawn that still looks like our `caddy run` for this config.
		if pid := e.Process.PID; pid > 0 && pidMatches(pid, e.ConfigPath) {
			_ = m.terminate(pid)
		}
	}
	if err := m.update(id, func(x *Engagement) { x.Process = nil }); err != nil {
		return View{}, "", err
	}
	v, err := m.Get(ctx, id)
	return v, action, err
}

func (m *Manager) terminate(pid int) error {
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return err
	}
	deadline := time.Now().Add(killWait)
	for time.Now().Before(deadline) {
		if !pidAlive(pid) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}

func statusOf(ctx context.Context, socket string) (caddydclient.StatusResponse, error) {
	c := &caddydclient.Client{SocketPath: socket}
	return c.Status(ctx)
}

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

func newID() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
