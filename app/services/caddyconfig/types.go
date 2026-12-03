// Package caddyconfig decodes and validates redirector kcaddy.yaml documents.
//
// This is distinct from app/config (framework serve YAML). Do not call
// config.Parse for redirector files.
//
// helpers surface: paths, helpers.{headers,filters,matchers,reverse_proxy}.
// adds top-level coraza: tuning (no Off/enabled/engine knobs).
// adds top-level fingerprints.ja4h + sites[].ja4_upstream_header.
// Top-level Caddyfile/sites allowlists land in a later change. Unknown keys inside validated
// objects are rejected.
package caddyconfig

import (
	"fmt"
	"strings"
)

// Severity for an Issue. Errors refuse build; warnings (e.g. custom_caddyfile) do not.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Issue is one validation problem. JSON validate must emit the full set.
type Issue struct {
	Path         string   `json:"path"`
	Message      string   `json:"message"`
	Received     string   `json:"received,omitempty"`
	ReceivedKind string   `json:"receivedKind,omitempty"`
	Example      string   `json:"example,omitempty"`
	Line         int      `json:"line,omitempty"`
	Column       int      `json:"column,omitempty"`
	Code         string   `json:"code"`
	Severity     Severity `json:"severity"`
}

// IssueBag accumulates issues without stopping at the first.
type IssueBag struct {
	items []Issue
}

// Add appends an issue, filling Example from the path map when empty.
func (b *IssueBag) Add(iss Issue) {
	if iss.Severity == "" {
		iss.Severity = SeverityError
	}
	if iss.Example == "" {
		iss.Example = ExampleForPath(iss.Path)
	}
	b.items = append(b.items, iss)
}

// Len returns the number of issues.
func (b *IssueBag) Len() int { return len(b.items) }

// Items returns a copy of accumulated issues.
func (b *IssueBag) Items() []Issue {
	out := make([]Issue, len(b.items))
	copy(out, b.items)
	return out
}

// PathsConfig is the optional runtime layout under a single root.
type PathsConfig struct {
	Root      string `yaml:"root"`
	ConfigDir string `yaml:"config_dir"`
	WWW       string `yaml:"www"`
	Log       string `yaml:"log"`
	Storage   string `yaml:"storage"`
	Assets    string `yaml:"assets"`
}

// HeaderProfile is helpers.headers.<name>.
type HeaderProfile struct {
	Set   []string `yaml:"set"`
	Strip []string `yaml:"strip"`
	Defer *bool    `yaml:"defer"`
}

// FilterProfile is helpers.filters.<name>.
type FilterProfile struct {
	Type     string   `yaml:"type"`
	Kind     string   `yaml:"kind"`
	List     []string `yaml:"list"`
	ListFile string   `yaml:"list_file"`
	Source   any      `yaml:"source"` // string or []string
}

// HeaderSetStrip is reverse_proxy header_up / header_down.
type HeaderSetStrip struct {
	Set   []string
	Strip []string
}

// ReverseProxyTransport is helpers.reverse_proxy.<name>.transport.
type ReverseProxyTransport struct {
	Mode                  string
	TLSInsecureSkipVerify *bool
	TLSServerName         string
	CustomConfig          string
}

// HandleResponseError is handle_response.error.
type HandleResponseError struct {
	Message string
	Status  int
	Set     bool // whether error mapping was present
}

// HandleResponseDef is reverse_proxy.handle_response entries.
type HandleResponseDef struct {
	Matcher string
	Error   HandleResponseError
}

// MatcherProfile is helpers.matchers.<name>.
type MatcherProfile struct {
	Name    string
	Clauses []map[string]any
}

// ReverseProxy is helpers.reverse_proxy.<name>.
type ReverseProxy struct {
	Matcher           string
	URI               string
	Transport         *ReverseProxyTransport
	HeaderUp          *HeaderSetStrip
	HeaderDown        *HeaderSetStrip
	CustomConfig      string
	MatchersTemplates any // string | []string
	HandleResponse    []HandleResponseDef
}

// CorazaRotation is coraza.rotation (size rotation docs + retain_days sweeper).
type CorazaRotation struct {
	MaxSizeMB  int    `yaml:"max_size_mb"`
	Keep       int    `yaml:"keep"`
	RetainDays int    `yaml:"retain_days"`
	DirMode    string `yaml:"dir_mode"`
}

// CorazaConfig is top-level coraza: tuning. No Off/enabled knobs.
type CorazaConfig struct {
	CRSEnabled             bool           `yaml:"crs_enabled"`
	RequestBodyAccess      bool           `yaml:"request_body_access"`
	AuditLogParts          string         `yaml:"audit_log_parts"`
	Rotation               CorazaRotation `yaml:"rotation"`
	AuditLogRelevantStatus string         `yaml:"audit_log_relevant_status"` // reserved/docs-only
	CRSVersionPin          string         `yaml:"crs_version_pin"`           // read-only/status
}

// FingerprintsConfig is top-level fingerprints:. JA4 stays forced inject.
type FingerprintsConfig struct {
	JA4H bool `yaml:"ja4h"` // default false when omitted
}

// HoneypotConfig is top-level honeypot: (signatures-page-explanation S2).
type HoneypotConfig struct {
	Mode        string
	TriggerPath string
	SitesAll    bool
	Sites       []string
	IPSource    string
	UAHeader    string
	RetainDays  int
}

// Document is the redirector config (full schema).
type Document struct {
	ForceRebuild   *bool
	Paths          *PathsConfig
	Coraza         *CorazaConfig
	Fingerprints   *FingerprintsConfig
	Honeypot       *HoneypotConfig
	Headers        map[string]HeaderProfile
	Filters        map[string]FilterProfile
	Matchers       map[string]MatcherProfile
	ReverseProxies map[string]ReverseProxy
	Caddyfile      *CaddyfileConfig
	Sites          []SiteConfig
}

// FormatText renders issues for --format text.
func FormatText(issues []Issue) string {
	if len(issues) == 0 {
		return "configuration is valid"
	}
	var b strings.Builder
	b.WriteString("configuration validation failed:\n")
	fmt.Fprintf(&b, "- total issues: %d\n\n", len(issues))
	const maxItems = 6
	for i, iss := range issues {
		if i >= maxItems {
			fmt.Fprintf(&b, "... and %d more issue(s). Fix the first ones and retry.\n", len(issues)-maxItems)
			break
		}
		fmt.Fprintf(&b, "%d) path: %s\n", i+1, iss.Path)
		fmt.Fprintf(&b, "   problem: %s\n", iss.Message)
		if iss.ReceivedKind != "" {
			fmt.Fprintf(&b, "   received type: %s\n", iss.ReceivedKind)
		}
		if iss.Received != "" {
			fmt.Fprintf(&b, "   received value: %s\n", iss.Received)
		}
		if iss.Line > 0 {
			fmt.Fprintf(&b, "   at: line %d column %d\n", iss.Line, iss.Column)
		}
		if iss.Example != "" {
			fmt.Fprintf(&b, "   example: %s\n", iss.Example)
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}
