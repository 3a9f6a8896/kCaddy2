package logs

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
)

const (
	curlStreamMaxBytes = 8192
	portScanTimeout    = 2 * time.Second
)

func runRealHealthCheck(req api.HealthCheckRequest) api.HealthCheckResult {
	kind := api.HealthCheckResultKind(req.Kind)
	if kind == "" {
		kind = api.HealthCheckResultKindPing
	}
	target := ""
	if req.Target != nil {
		target = strings.TrimSpace(*req.Target)
	}
	completedAt := time.Now().UTC()
	result := api.HealthCheckResult{
		Kind:        kind,
		CompletedAt: &completedAt,
	}

	switch kind {
	case api.HealthCheckResultKindPing:
		result.Status, result.Output = tcpPing(target)
	case api.HealthCheckResultKindHttpReachability:
		urlStr := target
		if req.Url != nil && *req.Url != "" {
			urlStr = *req.Url
		}
		result.Status, result.Reachable, result.Output = httpReachability(urlStr)
	case api.HealthCheckResultKindPortScan:
		result.Status, result.PortResults, result.Output = portScan(target, req.Ports)
	case api.HealthCheckResultKindCurlStream:
		result.Status, result.Output = curlStream(target)
	case api.HealthCheckResultKindTraceroute:
		out := "traceroute not available in this environment (waiver: use ping, port_scan, or http_reachability)"
		result.Status = api.Partial
		result.Output = &out
	default:
		out := "unsupported health check kind"
		result.Status = api.Failed
		result.Output = &out
	}
	return result
}

func portScan(host string, ports *[]int32) (api.HealthCheckResultStatus, *[]struct {
	Open bool  `json:"open"`
	Port int32 `json:"port"`
}, *string) {
	if host == "" {
		out := "target host required"
		return api.Failed, nil, &out
	}
	host = normalizeHost(host)
	if ports == nil || len(*ports) == 0 {
		out := "ports required for port_scan"
		return api.Failed, nil, &out
	}
	results := make([]struct {
		Open bool  `json:"open"`
		Port int32 `json:"port"`
	}, 0, len(*ports))
	openCount := 0
	lines := make([]string, 0, len(*ports))
	for _, port := range *ports {
		open := tcpPortOpen(host, port)
		if open {
			openCount++
		}
		results = append(results, struct {
			Open bool  `json:"open"`
			Port int32 `json:"port"`
		}{Open: open, Port: port})
		state := "closed"
		if open {
			state = "open"
		}
		lines = append(lines, fmt.Sprintf("%d/%s", port, state))
	}
	out := fmt.Sprintf("port_scan %s: %s", host, strings.Join(lines, ", "))
	status := api.Ok
	if openCount == 0 {
		status = api.Failed
	}
	return status, &results, &out
}

func tcpPortOpen(host string, port int32) bool {
	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	ctx, cancel := context.WithTimeout(context.Background(), portScanTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func curlStream(rawTarget string) (api.HealthCheckResultStatus, *string) {
	if rawTarget == "" {
		out := "target url or host required"
		return api.Failed, &out
	}
	rawURL := rawTarget
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "http://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		out := err.Error()
		return api.Failed, &out
	}
	if err := assertSafeHealthTarget(u); err != nil {
		out := "target blocked"
		return api.Failed, &out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		out := err.Error()
		return api.Failed, &out
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		out := err.Error()
		return api.Failed, &out
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, curlStreamMaxBytes))
	out := fmt.Sprintf("GET %s → %d\n%s", u.String(), resp.StatusCode, string(body))
	if resp.StatusCode >= 400 {
		return api.Failed, &out
	}
	return api.Ok, &out
}

func assertSafeHealthTarget(u *url.URL) error {
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("blocked")
	}
	if ip := net.ParseIP(host); ip != nil {
		if blockedHealthIP(ip) {
			return fmt.Errorf("blocked")
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(context.Background(), host)
	if err != nil {
		return fmt.Errorf("resolve failed")
	}
	for _, addr := range ips {
		if blockedHealthIP(addr.IP) {
			return fmt.Errorf("blocked")
		}
	}
	return nil
}

func blockedHealthIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
}

func normalizeHost(host string) string {
	if strings.Contains(host, "://") {
		host = strings.TrimPrefix(strings.TrimPrefix(host, "http://"), "https://")
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host
}

func tcpPing(host string) (api.HealthCheckResultStatus, *string) {
	if host == "" {
		out := "target host required"
		return api.Failed, &out
	}
	host = normalizeHost(host)
	addr := net.JoinHostPort(host, "80")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		out := fmt.Sprintf("tcp dial %s failed: %v", addr, err)
		return api.Failed, &out
	}
	_ = conn.Close()
	out := fmt.Sprintf("tcp connect %s ok", addr)
	return api.Ok, &out
}

func httpReachability(rawURL string) (api.HealthCheckResultStatus, *bool, *string) {
	if rawURL == "" {
		out := "url required"
		f := false
		return api.Failed, &f, &out
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "https://" + rawURL
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		out := err.Error()
		f := false
		return api.Failed, &f, &out
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		out := err.Error()
		f := false
		return api.Failed, &f, &out
	}
	defer resp.Body.Close()
	ok := resp.StatusCode < 500
	out := fmt.Sprintf("HEAD %s → %d", rawURL, resp.StatusCode)
	if ok {
		return api.Ok, &ok, &out
	}
	return api.Failed, &ok, &out
}
