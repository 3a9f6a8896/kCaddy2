package clientcli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// udsSocketName mirrors agentcli/local.SocketName (agent.sock). Duplicated
// rather than imported: clientcli must stay independent of the daemon package
// (isolation) — it only ever dials the socket, never binds or
// validates it. Caddy daemon control (caddyd.sock) is under `kcaddy caddy`
// and must not overwrite this path.
const udsSocketName = "agent.sock"

// udsDialTimeout bounds how long kcaddy waits to dial the local control
// socket before reporting the agent as unreachable.
const udsDialTimeout = 5 * time.Second

// errLocalUnreachable is returned when the local UDS control socket cannot be
// dialed (kcaddy-agent not running, or no XDG_RUNTIME_DIR).
var errLocalUnreachable = errors.New("kcaddy-agent not reachable on UDS")

// defaultSocketPath resolves the local control socket path kcaddy dials by
// default for agent health: $XDG_RUNTIME_DIR/kcaddy/agent.sock. It
// performs no validation or directory creation — that is kcaddy-agent's
// responsibility as the binding side.
func defaultSocketPath() (string, error) {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		return "", fmt.Errorf("XDG_RUNTIME_DIR is not set; local control socket unavailable (use --server)")
	}
	return filepath.Join(runtimeDir, "kcaddy", udsSocketName), nil
}

// udsHTTPClient returns an http.Client that dials socketPath over a Unix
// domain socket for every request, regardless of the request URL host.
func udsHTTPClient(socketPath string) *http.Client {
	return &http.Client{
		Timeout: udsDialTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
			},
		},
	}
}

// getLocalJSON issues an HTTP GET for urlPath (e.g. "/local/v1/status") over
// the default local control UDS socket — no TCP, no network — and decodes
// the JSON response body into out.
func getLocalJSON(ctx context.Context, urlPath string, out any) error {
	sockPath, err := defaultSocketPath()
	if err != nil {
		return fmt.Errorf("%w: %w", errLocalUnreachable, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://local"+urlPath, nil)
	if err != nil {
		return err
	}

	resp, err := udsHTTPClient(sockPath).Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", errLocalUnreachable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("local control %s returned %d", urlPath, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
