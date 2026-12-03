// Package uds provides shared Unix domain socket bind helpers for local
// control channels (agent.sock, caddyd.sock, …). Platform imports nothing
// in app/ — only stdlib + golang.org/x/sys.
//
// Security semantics: unlink-before-listen, 0700 runtime subdir,
// 0600 socket mode, refuse /tmp and world-writable parents; Linux
// SO_PEERCRED self-uid checks via WrapPeerCred.
package uds

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// SocketDirMode is the required (and enforced) mode for the kcaddy runtime
// subdirectory that holds a control socket.
const SocketDirMode = 0o700

// SocketMode is the required (and enforced) mode for the bound socket file.
const SocketMode = 0o600

// dialProbeTimeout bounds the liveness probe used before refusing to start
// when a stale/hostile socket cannot be unlinked.
const dialProbeTimeout = 200 * time.Millisecond

// ResolvePath resolves $XDG_RUNTIME_DIR, validates and prepares the
// kcaddy control-socket directory (creating it 0700 if absent), and returns
// the full socket path for socketName. It refuses to resolve under /tmp or
// any world-writable runtime directory.
func ResolvePath(socketName string) (string, error) {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		return "", fmt.Errorf("XDG_RUNTIME_DIR is not set; cannot determine local control socket path")
	}

	dir, err := EnsureSocketDir(runtimeDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, socketName), nil
}

// EnsureSocketDir validates runtimeDir and creates (or repairs the mode of)
// the "kcaddy" subdirectory that will hold the control socket. It refuses
// runtime directories that resolve under /tmp or are world-writable.
func EnsureSocketDir(runtimeDir string) (string, error) {
	if err := validateRuntimeDir(runtimeDir); err != nil {
		return "", err
	}

	dir := filepath.Join(runtimeDir, "kcaddy")
	if err := os.MkdirAll(dir, SocketDirMode); err != nil {
		return "", fmt.Errorf("create socket dir %q: %w", dir, err)
	}
	if err := os.Chmod(dir, SocketDirMode); err != nil {
		return "", fmt.Errorf("chmod socket dir %q: %w", dir, err)
	}

	info, err := os.Lstat(dir)
	if err != nil {
		return "", fmt.Errorf("stat socket dir %q: %w", dir, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("socket dir %q is a symlink; refusing", dir)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("socket dir %q is not private (mode %o); refusing", dir, info.Mode().Perm())
	}
	return dir, nil
}

// validateRuntimeDir refuses runtime directories under /tmp or with
// group/world-writable permissions.
func validateRuntimeDir(dir string) error {
	if dir == "" {
		return fmt.Errorf("runtime dir is empty")
	}
	clean := filepath.Clean(dir)
	if clean == "/tmp" || strings.HasPrefix(clean, "/tmp/") {
		return fmt.Errorf("runtime dir %q resolves under /tmp; refusing (D045: UDS only under $XDG_RUNTIME_DIR)", dir)
	}

	info, err := os.Stat(clean)
	if err != nil {
		return fmt.Errorf("stat runtime dir %q: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("runtime dir %q is not a directory", dir)
	}
	if info.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("runtime dir %q is world-writable; refusing", dir)
	}
	return nil
}

// Listen binds a Unix domain socket at path, unlinking any stale socket file
// first (unlink-before-listen). If the unlink fails for a reason other than
// "does not exist" and a live server answers a dial on the same path, Listen
// refuses to start rather than binding over a hostile or already-live
// socket. On success the socket file is chmod'd to 0600.
func Listen(path string) (net.Listener, error) {
	if err := unlinkBeforeListen(path); err != nil {
		return nil, err
	}

	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen on %q: %w", path, err)
	}

	if err := os.Chmod(path, SocketMode); err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("chmod socket %q: %w", path, err)
	}
	return ln, nil
}

func unlinkBeforeListen(path string) error {
	err := unix.Unlink(path)
	switch {
	case err == nil, errors.Is(err, fs.ErrNotExist):
		return nil
	default:
		if dialLive(path) {
			return fmt.Errorf("refusing to start: socket %q appears live and could not be unlinked: %w", path, err)
		}
		return fmt.Errorf("unlink stale socket %q: %w", path, err)
	}
}

// dialLive reports whether a Unix domain socket at path currently has a live
// listener answering connections.
func dialLive(path string) bool {
	conn, err := net.DialTimeout("unix", path, dialProbeTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
