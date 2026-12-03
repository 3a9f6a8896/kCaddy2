// Package caddyproc manages a stock Caddy subprocess (run / reload / stop).
// Hardening: absolute binary path, argv arrays only — never sh -c.
package caddyproc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// DefaultTailBytes caps retained stdout/stderr for status surfaces.
const DefaultTailBytes = 8 << 10 // 8 KiB

// shellMeta are characters rejected in the caddy binary path (injection / PATH tricks).
const shellMeta = "$;`|&\"'\\ \n\r*(){}[]<>!#?"

// ErrNotRunning is returned when Reload/Stop is called without a live child.
var ErrNotRunning = errors.New("caddy process not running")

// ErrUnsafeBinaryPath is returned when the binary path contains shell metacharacters
// or is otherwise unsafe to exec.
var ErrUnsafeBinaryPath = errors.New("unsafe caddy binary path")

// Manager owns one stock caddy child process.
type Manager struct {
	bin       string
	tailBytes int

	mu     sync.Mutex
	cmd    *exec.Cmd
	cancel context.CancelFunc
	done   chan error
	exited *atomic.Bool // set by the Wait goroutine; avoids reading cmd.ProcessState concurrently
	stdout *tailBuffer
	stderr *tailBuffer

	lastConfig string
}

// Option configures a Manager.
type Option func(*Manager)

// WithTailBytes sets how many trailing bytes of stdout/stderr to retain.
func WithTailBytes(n int) Option {
	return func(m *Manager) {
		if n > 0 {
			m.tailBytes = n
		}
	}
}

// ResolveBinary returns an absolute path to the caddy binary.
// If path is empty, uses exec.LookPath("caddy"). Rejects shell metacharacters.
func ResolveBinary(path string) (string, error) {
	var resolved string
	var err error
	if path == "" {
		resolved, err = exec.LookPath("caddy")
		if err != nil {
			return "", fmt.Errorf("look up caddy binary: %w", err)
		}
	} else {
		if strings.ContainsAny(path, shellMeta) {
			return "", fmt.Errorf("%w: %q", ErrUnsafeBinaryPath, path)
		}
		resolved = path
		if !filepath.IsAbs(resolved) {
			resolved, err = exec.LookPath(path)
			if err != nil {
				return "", fmt.Errorf("look up caddy binary %q: %w", path, err)
			}
		}
	}
	if strings.ContainsAny(resolved, shellMeta) {
		return "", fmt.Errorf("%w: %q", ErrUnsafeBinaryPath, resolved)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("absolute path for caddy binary: %w", err)
	}
	if strings.ContainsAny(abs, shellMeta) {
		return "", fmt.Errorf("%w: %q", ErrUnsafeBinaryPath, abs)
	}
	fi, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("stat caddy binary %q: %w", abs, err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("caddy binary %q is a directory", abs)
	}
	return abs, nil
}

// New creates a Manager for an already-resolved absolute binary path.
// Prefer NewFromPath which calls ResolveBinary.
func New(absoluteBin string, opts ...Option) (*Manager, error) {
	if absoluteBin == "" {
		return nil, fmt.Errorf("caddy binary path is empty")
	}
	if !filepath.IsAbs(absoluteBin) {
		return nil, fmt.Errorf("caddy binary must be absolute: %q", absoluteBin)
	}
	if strings.ContainsAny(absoluteBin, shellMeta) {
		return nil, fmt.Errorf("%w: %q", ErrUnsafeBinaryPath, absoluteBin)
	}
	m := &Manager{bin: absoluteBin, tailBytes: DefaultTailBytes}
	for _, o := range opts {
		o(m)
	}
	return m, nil
}

// NewFromPath resolves path (or PATH lookup) then constructs a Manager.
func NewFromPath(path string, opts ...Option) (*Manager, error) {
	bin, err := ResolveBinary(path)
	if err != nil {
		return nil, err
	}
	return New(bin, opts...)
}

// Binary returns the absolute caddy binary path.
func (m *Manager) Binary() string {
	return m.bin
}

// Start runs `caddy run --config <configPath>` as a child (argv only).
// configPath is passed as a separate argv element — never interpolated into a shell.
func (m *Manager) Start(ctx context.Context, configPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reapLocked()
	if m.cmd != nil && m.cmd.Process != nil {
		return fmt.Errorf("caddy already running (pid %d)", m.cmd.Process.Pid)
	}
	if configPath == "" {
		return fmt.Errorf("config path is empty")
	}
	if !filepath.IsAbs(configPath) {
		abs, err := filepath.Abs(configPath)
		if err != nil {
			return fmt.Errorf("absolute config path: %w", err)
		}
		configPath = abs
	}

	runCtx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(runCtx, m.bin, "run", "--config", configPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	out := newTailBuffer(m.tailBytes)
	errBuf := newTailBuffer(m.tailBytes)
	cmd.Stdout = out
	cmd.Stderr = errBuf

	if err := cmd.Start(); err != nil {
		cancel()
		return fmt.Errorf("start caddy: %w", err)
	}

	done := make(chan error, 1)
	exited := &atomic.Bool{}
	go func() {
		err := cmd.Wait()
		exited.Store(true)
		done <- err
	}()

	m.cmd = cmd
	m.cancel = cancel
	m.done = done
	m.exited = exited
	m.stdout = out
	m.stderr = errBuf
	m.lastConfig = configPath
	return nil
}

// Reload runs `caddy reload --config <configPath>` against the live admin API
// of the child (argv only). Failure returns an error; the previous config keeps serving.
func (m *Manager) Reload(ctx context.Context, configPath string) error {
	m.mu.Lock()
	m.reapLocked()
	running := m.cmd != nil && m.cmd.Process != nil
	bin := m.bin
	m.mu.Unlock()
	if !running {
		return ErrNotRunning
	}
	if configPath == "" {
		return fmt.Errorf("config path is empty")
	}
	if !filepath.IsAbs(configPath) {
		abs, err := filepath.Abs(configPath)
		if err != nil {
			return fmt.Errorf("absolute config path: %w", err)
		}
		configPath = abs
	}

	cmd := exec.CommandContext(ctx, bin, "reload", "--config", configPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("caddy reload: %s: %w", msg, err)
	}
	m.mu.Lock()
	m.lastConfig = configPath
	m.mu.Unlock()
	return nil
}

// Stop gracefully stops the child (SIGTERM to process group), then waits up to grace.
// If still alive after grace, SIGKILL.
func (m *Manager) Stop(grace time.Duration) error {
	m.mu.Lock()
	cmd := m.cmd
	cancel := m.cancel
	done := m.done
	m.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return ErrNotRunning
	}
	if grace <= 0 {
		grace = 5 * time.Second
	}

	pgid := cmd.Process.Pid
	_ = syscall.Kill(-pgid, syscall.SIGTERM)

	select {
	case err := <-done:
		m.clearProc()
		if cancel != nil {
			cancel()
		}
		if err != nil && !isExitOK(err) {
			return err
		}
		return nil
	case <-time.After(grace):
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		err := <-done
		m.clearProc()
		if cancel != nil {
			cancel()
		}
		if err != nil && !isExitOK(err) {
			return err
		}
		return nil
	}
}

func (m *Manager) clearProc() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cmd = nil
	m.cancel = nil
	m.done = nil
	m.exited = nil
}

// reapLocked clears a finished child handle while m.mu is held.
// Wait already completed when exited is set; do not receive on m.done
// (Stop owns that) and do not call locking clearProc (would deadlock).
func (m *Manager) reapLocked() {
	if m.cmd == nil || m.exited == nil || !m.exited.Load() {
		return
	}
	if m.cancel != nil {
		m.cancel()
	}
	m.cmd = nil
	m.cancel = nil
	m.done = nil
	m.exited = nil
}

// Status snapshots process + log tails.
type Status struct {
	Running    bool
	PID        int
	ConfigPath string
	Binary     string
	StdoutTail string
	StderrTail string
}

// Status returns a snapshot safe for control-plane surfaces.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reapLocked()
	s := Status{Binary: m.bin, ConfigPath: m.lastConfig}
	if m.cmd != nil && m.cmd.Process != nil {
		s.Running = true
		s.PID = m.cmd.Process.Pid
	}
	if m.stdout != nil {
		s.StdoutTail = m.stdout.String()
	}
	if m.stderr != nil {
		s.StderrTail = m.stderr.String()
	}
	return s
}

func isExitOK(err error) bool {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		// SIGTERM/SIGKILL from Stop are expected.
		return true
	}
	return err == nil
}

// tailBuffer keeps the last n bytes written.
type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func newTailBuffer(max int) *tailBuffer {
	return &tailBuffer{max: max}
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// Ensure tailBuffer implements io.Writer.
var _ io.Writer = (*tailBuffer)(nil)
