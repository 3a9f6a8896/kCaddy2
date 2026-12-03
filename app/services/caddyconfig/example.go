package caddyconfig

import "strings"

// ExampleForPath returns a worked example for common mistake paths (Python parity).
func ExampleForPath(path string) string {
	switch {
	case path == "honeypot" || strings.HasPrefix(path, "honeypot."):
		return `honeypot: { mode: observe, trigger_path: /honeypot, sites: [main, shop], ip_source: remote_ip, ua_header: User-Agent, retain_days: 30 }`
	case strings.Contains(path, "trusted_proxies"):
		return `Caddyfile.trusted_proxies: { ranges: ["10.0.0.0/8"], headers: ["X-Forwarded-For"], strict: true }`
	case strings.Contains(path, "matchers_templates") || strings.Contains(path, "helpers.matchers"):
		return `helpers.matchers.<profile>: [ {host: "example.com"}, ... ] or { name?: str, clauses: [...] }`
	case strings.Contains(path, "helpers.reverse_proxy") || strings.Contains(path, "rpx."):
		return `helpers.reverse_proxy.<profile>: { uri: "http://upstream", optional header_up/down, transport, handle_response }`
	case strings.Contains(path, ".set"):
		return `set: ["Server: nginx/1.18.0", "X-Frame-Options: SAMEORIGIN"]`
	case strings.Contains(path, ".strip"):
		return `strip: ["X-Powered-By", "Server"]`
	case strings.HasPrefix(path, "helpers.filters.") || strings.Contains(path, "filters."):
		return `helpers.filters.<profile>: { type, kind, list/list_file, optional source: remote_ip|client_ip for ip }`
	case strings.HasPrefix(path, "helpers.headers.") || strings.Contains(path, "headers."):
		return `helpers.headers.<profile>: { set: ["Name: value"], strip: ["Name"], defer: true|false }`
	case path == "paths.root" || strings.HasSuffix(path, "paths.root"):
		return `paths: { root: "/etc/caddy" }`
	case strings.HasPrefix(path, "paths."):
		return `paths.<segment>: single path segment (no / or ..)`
	case strings.HasPrefix(path, "coraza."):
		return `coraza: { crs_enabled: false, request_body_access: false, audit_log_parts: "ABCFHZ", rotation: { max_size_mb: 100, keep: 7, retain_days: 14, dir_mode: "0750" } }`
	case strings.HasPrefix(path, "fingerprints."):
		return `fingerprints: { ja4h: false }`
	case strings.Contains(path, "ja4_upstream_header"):
		return `ja4_upstream_header: CloudFront-Viewer-JA4-Fingerprint`
	default:
		return ""
	}
}
