package caddyconfig

import (
	"strings"
)

// LogConfig is Caddy log { } (global or per-site).
type LogConfig struct {
	LoggerName   string
	Hostnames    []string
	NoHostname   *bool
	Output       string
	Auto         *bool
	Format       string
	Level        string
	Include      []string
	Exclude      []string
	CustomConfig string
}

// HttpOptions is http/https toggles + ports.
type HttpOptions struct {
	HTTP      *bool
	HTTPS     *bool
	HTTPPort  *int
	HTTPSPort *int
}

// RespondOptions is respond body/code.
type RespondOptions struct {
	Body string
	Code *int
}

// RewriteItem is a rewrite directive.
type RewriteItem struct {
	Matcher   string
	RewriteTo string
}

// StandaloneError is error [<matcher>] <status> [<message>].
type StandaloneError struct {
	Message string
	Status  int
	Matcher string
	Set     bool
}

// RootOptions is root { } blocks.
type RootOptions struct {
	Matcher      string
	Path         string
	FileServer   *bool
	Rewrites     []RewriteItem
	CustomConfig string
	Error        []StandaloneError
}

// HandleDef is handle / handle_path / handle_errors entries.
type HandleDef struct {
	Mode                 string
	Matcher              any // string | int
	Root                 *RootOptions
	ReverseProxyTemplate string
	Rewrites             []RewriteItem
	Respond              *RespondOptions
	CustomConfig         string
	MatchersTemplates    any
	HeadersTemplate      string
	Error                []StandaloneError
}

// SiteConfig is one sites[] entry.
type SiteConfig struct {
	Domains              any // string | []string
	Sitename             string
	Group                string
	Enable               *bool
	HTTP                 *HttpOptions
	Respond              *RespondOptions
	Encode               string
	Root                 *RootOptions
	ReverseProxyTemplate string
	Handle               []HandleDef
	HeadersTemplate      string
	FiltersTemplates     []string
	MatchersTemplates    any
	TLS                  any // string | bool
	ResponseMatcher      string
	Rewrites             []RewriteItem
	CustomConfig         string
	Log                  *LogConfig
	Error                []StandaloneError
	// JA4UpstreamHeader is optional CDN/proxy JA4 override header name.
	// Empty string means unset (local-only JA4). Empty/whitespace when set is a decode error.
	JA4UpstreamHeader string
	Honeypot          *SiteHoneypot
}

// SiteHoneypot is sites[].honeypot (ua_header override only).
type SiteHoneypot struct {
	UAHeader string
}

// TrustedProxies is Caddyfile.trusted_proxies (server-wide client_ip trust).
type TrustedProxies struct {
	Ranges  []string
	Headers []string
	Strict  bool
}

// CaddyfileConfig is the top-level Caddyfile: mapping.
type CaddyfileConfig struct {
	ImportFolders            []string
	FiltersTemplates         []string
	MatchersTemplates        any
	HeadersTemplate          string
	AutoHTTPS                string
	Encode                   string
	HTTP                     *HttpOptions
	Respond                  *RespondOptions
	TLS                      any
	ResponseMatcher          string
	Rewrites                 []RewriteItem
	CustomConfig             string
	CustomCaddyfile          string
	CustomCaddyfileAssetPath string
	Log                      *LogConfig
	DefaultPage              string
	ReverseProxyTemplate     string
	Error                    []StandaloneError
	Handle                   []HandleDef
	TrustedProxies           *TrustedProxies
}

func pathLooksUnsafe(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if strings.Contains(s, "..") {
		return true
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\`) {
		return true
	}
	return false
}

func rejectUnsafePath(path, val, code string, bag *IssueBag) {
	if pathLooksUnsafe(val) {
		bag.Add(Issue{
			Path: path, Message: "path must not contain '..' or be absolute",
			Code: code, Received: val, ReceivedKind: "string",
		})
	}
}
