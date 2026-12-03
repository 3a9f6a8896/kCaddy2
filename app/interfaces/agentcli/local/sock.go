// Package local implements kcaddy-agent's local control channel: a Unix domain
// socket bound only under $XDG_RUNTIME_DIR/kcaddy, with unlink-before-listen
// safety, directory/socket mode enforcement, and (on Linux) SO_PEERCRED
// self-uid checks. See this reuses the "second server" lifecycle
// pattern only — never the Portal unauthenticated-TCP trust model.
//
// Bind/mode/peercred helpers live in app/platform/uds so caddydcli can share
// them without importing agentcli.
package local

import (
	"net"

	"github.com/3a9f6a8896/kcaddy2/app/platform/uds"
)

// SocketName is the UDS filename under the kcaddy runtime directory.
// Distinct from the Caddy daemon's caddyd.sock.
const SocketName = "agent.sock"

// SocketDirMode / SocketMode re-export platform UDS modes for callers that
// still reference the local package constants.
const (
	SocketDirMode = uds.SocketDirMode
	SocketMode    = uds.SocketMode
)

// ResolveSocketPath resolves $XDG_RUNTIME_DIR for agent.sock via platform/uds.
func ResolveSocketPath() (string, error) {
	return uds.ResolvePath(SocketName)
}

// EnsureSocketDir validates runtimeDir and creates (or repairs) the kcaddy
// subdirectory that holds the control socket.
func EnsureSocketDir(runtimeDir string) (string, error) {
	return uds.EnsureSocketDir(runtimeDir)
}

// Listen binds a Unix domain socket at path with unlink-before-listen and
// 0600 mode enforcement.
func Listen(path string) (net.Listener, error) {
	return uds.Listen(path)
}
