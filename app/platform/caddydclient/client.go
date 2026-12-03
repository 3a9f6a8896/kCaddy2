// Package caddydclient dials kcaddyd local control over caddyd.sock.
// Dial-only: imports app/platform/* only, never services.
package caddydclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/uds"
)

// SocketName is the Caddy daemon control socket under $XDG_RUNTIME_DIR/kcaddy.
const SocketName = "caddyd.sock"

const dialTimeout = 5 * time.Second

// ErrUnreachable is returned when caddyd.sock cannot be resolved or dialed.
var ErrUnreachable = errors.New("kcaddyd not reachable on UDS")

// HTTPError carries a non-2xx status from caddyd control routes.
type HTTPError struct {
	StatusCode int
	Summary    string
}

func (e *HTTPError) Error() string {
	if e == nil {
		return "caddyd control error"
	}
	if e.Summary != "" {
		return e.Summary
	}
	return fmt.Sprintf("caddyd control returned %d", e.StatusCode)
}

// Client talks HTTP-over-UDS to kcaddyd control routes.
type Client struct {
	// SocketPath overrides default uds.ResolvePath when non-empty (tests).
	SocketPath string
}

// New returns a client that dials the default caddyd.sock path.
func New() *Client {
	return &Client{}
}

// StatusResponse mirrors GET /local/v1/status JSON (control.StatusResponse).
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

// ReloadResponse mirrors POST /local/v1/reload JSON (control.ReloadResponse).
type ReloadResponse struct {
	OK           bool   `json:"ok"`
	Rebuilt      bool   `json:"rebuilt,omitempty"`
	Skipped      bool   `json:"skipped_unchanged,omitempty"`
	DurationMs   int64  `json:"duration_ms"`
	ConfigSHA256 string `json:"config_sha256,omitempty"`
	ErrorSummary string `json:"error_summary,omitempty"`
}

// StopResponse mirrors POST /local/v1/stop JSON on success.
type StopResponse struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// EffectiveConfigResponse mirrors GET /local/v1/effective-config JSON.
type EffectiveConfigResponse struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"size_bytes"`
	Mtime     string `json:"mtime,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ProcessInfo mirrors a single entry from GET /local/v1/processes.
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

// ProcessList mirrors GET /local/v1/processes JSON.
type ProcessList struct {
	KcaddydReachable bool          `json:"kcaddyd_reachable"`
	MetricsAvailable bool          `json:"metrics_available"`
	MetricsWarning   string        `json:"metrics_warning,omitempty"`
	Data             []ProcessInfo `json:"data"`
}

// Status calls GET /local/v1/status.
func (c *Client) Status(ctx context.Context) (StatusResponse, error) {
	var out StatusResponse
	err := c.getJSON(ctx, "/local/v1/status", &out)
	return out, err
}

// Reload calls POST /local/v1/reload. On HTTP 409 the ReloadResponse is still
// decoded; the returned error carries error_summary for callers.
func (c *Client) Reload(ctx context.Context, force bool) (ReloadResponse, error) {
	resp, err := c.postJSON(ctx, "/local/v1/reload", map[string]any{"force": force})
	if err != nil {
		return ReloadResponse{}, err
	}
	defer resp.Body.Close()

	var out ReloadResponse
	if decErr := json.NewDecoder(resp.Body).Decode(&out); decErr != nil {
		return out, fmt.Errorf("parse reload response: %w", decErr)
	}
	if resp.StatusCode != http.StatusOK {
		summary := out.ErrorSummary
		if summary == "" {
			summary = fmt.Sprintf("reload returned %d", resp.StatusCode)
		}
		return out, &HTTPError{StatusCode: resp.StatusCode, Summary: summary}
	}
	return out, nil
}

// Restart calls POST /local/v1/restart with optional grace_ms (route).
func (c *Client) Restart(ctx context.Context, graceMs int64) (ReloadResponse, error) {
	body := map[string]any{}
	if graceMs > 0 {
		body["grace_ms"] = graceMs
	}
	resp, err := c.postJSON(ctx, "/local/v1/restart", body)
	if err != nil {
		return ReloadResponse{}, err
	}
	defer resp.Body.Close()

	var out ReloadResponse
	if decErr := json.NewDecoder(resp.Body).Decode(&out); decErr != nil {
		return out, fmt.Errorf("parse restart response: %w", decErr)
	}
	if resp.StatusCode != http.StatusOK {
		summary := out.ErrorSummary
		if summary == "" {
			summary = fmt.Sprintf("restart returned %d", resp.StatusCode)
		}
		return out, &HTTPError{StatusCode: resp.StatusCode, Summary: summary}
	}
	return out, nil
}

// Stop calls POST /local/v1/stop with optional grace_ms.
func (c *Client) Stop(ctx context.Context, graceMs int64) (StopResponse, error) {
	body := map[string]any{}
	if graceMs > 0 {
		body["grace_ms"] = graceMs
	}
	resp, err := c.postJSON(ctx, "/local/v1/stop", body)
	if err != nil {
		return StopResponse{}, err
	}
	defer resp.Body.Close()

	var out StopResponse
	if decErr := json.NewDecoder(resp.Body).Decode(&out); decErr != nil {
		return out, fmt.Errorf("parse stop response: %w", decErr)
	}
	if resp.StatusCode != http.StatusOK {
		errMsg := out.Error
		if errMsg == "" {
			errMsg = fmt.Sprintf("stop returned %d", resp.StatusCode)
		}
		return out, &HTTPError{StatusCode: resp.StatusCode, Summary: errMsg}
	}
	return out, nil
}

// Start calls POST /local/v1/start (route).
func (c *Client) Start(ctx context.Context) (ReloadResponse, error) {
	resp, err := c.postJSON(ctx, "/local/v1/start", nil)
	if err != nil {
		return ReloadResponse{}, err
	}
	defer resp.Body.Close()

	var out ReloadResponse
	if decErr := json.NewDecoder(resp.Body).Decode(&out); decErr != nil {
		return out, fmt.Errorf("parse start response: %w", decErr)
	}
	if resp.StatusCode != http.StatusOK {
		summary := out.ErrorSummary
		if summary == "" {
			summary = fmt.Sprintf("start returned %d", resp.StatusCode)
		}
		return out, &HTTPError{StatusCode: resp.StatusCode, Summary: summary}
	}
	return out, nil
}

// Processes calls GET /local/v1/processes (route).
func (c *Client) Processes(ctx context.Context) (ProcessList, error) {
	var out ProcessList
	err := c.getJSON(ctx, "/local/v1/processes", &out)
	return out, err
}

// EffectiveConfig calls GET /local/v1/effective-config.
func (c *Client) EffectiveConfig(ctx context.Context) (EffectiveConfigResponse, error) {
	resp, err := c.doRequest(ctx, http.MethodGet, "/local/v1/effective-config", nil)
	if err != nil {
		return EffectiveConfigResponse{}, err
	}
	defer resp.Body.Close()

	var out EffectiveConfigResponse
	if decErr := json.NewDecoder(resp.Body).Decode(&out); decErr != nil {
		return out, fmt.Errorf("parse effective-config response: %w", decErr)
	}
	if resp.StatusCode != http.StatusOK {
		errMsg := out.Error
		if errMsg == "" {
			errMsg = fmt.Sprintf("effective-config returned %d", resp.StatusCode)
		}
		return out, fmt.Errorf("effective-config failed: %s", errMsg)
	}
	return out, nil
}

func (c *Client) resolveSocketPath() (string, error) {
	if c != nil && c.SocketPath != "" {
		return c.SocketPath, nil
	}
	return uds.ResolvePath(SocketName)
}

func (c *Client) httpClient(socketPath string) *http.Client {
	return &http.Client{
		Timeout: dialTimeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
			},
		},
	}
}

func (c *Client) wrapUnreachable(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrUnreachable, err)
}

func (c *Client) getJSON(ctx context.Context, urlPath string, out any) error {
	resp, err := c.doRequest(ctx, http.MethodGet, urlPath, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("caddyd control %s returned %d", urlPath, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) postJSON(ctx context.Context, urlPath string, body any) (*http.Response, error) {
	var rdr *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	return c.doRequest(ctx, http.MethodPost, urlPath, rdr)
}

func (c *Client) doRequest(ctx context.Context, method, urlPath string, body io.Reader) (*http.Response, error) {
	sockPath, err := c.resolveSocketPath()
	if err != nil {
		return nil, c.wrapUnreachable(err)
	}

	req, err := http.NewRequestWithContext(ctx, method, "http://local"+urlPath, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient(sockPath).Do(req)
	if err != nil {
		return nil, c.wrapUnreachable(err)
	}
	return resp, nil
}
