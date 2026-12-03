package caddyconfig

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

var honeypotAllowedKeys = map[string]bool{
	"mode":         true,
	"trigger_path": true,
	"sites":        true,
	"ip_source":    true,
	"ua_header":    true,
	"retain_days":  true,
}

var siteHoneypotAllowedKeys = map[string]bool{
	"ua_header": true,
}

var trustedProxiesAllowedKeys = map[string]bool{
	"ranges":  true,
	"headers": true,
	"strict":  true,
}

const (
	defaultHoneypotMode        = "observe"
	defaultHoneypotTriggerPath = "/honeypot"
	defaultHoneypotIPSource    = "remote_ip"
	defaultHoneypotUAHeader    = "User-Agent"
	defaultHoneypotRetainDays  = 30
)

// DefaultHoneypotConfig returns the honeypot object used when honeypot: is omitted.
func DefaultHoneypotConfig() HoneypotConfig {
	return HoneypotConfig{
		Mode:        defaultHoneypotMode,
		TriggerPath: defaultHoneypotTriggerPath,
		IPSource:    defaultHoneypotIPSource,
		UAHeader:    defaultHoneypotUAHeader,
		RetainDays:  defaultHoneypotRetainDays,
	}
}

// DefaultTrustedProxyHeaders is the CloudFront-compatible client_ip_headers list (R5).
func DefaultTrustedProxyHeaders() []string {
	return []string{
		"CloudFront-Viewer-Address",
		"X-Forwarded-For",
		"True-Client-IP",
		"CF-Connecting-IP",
	}
}

// Participates reports whether sitename is in the honeypot trap set (R9).
func (h HoneypotConfig) Participates(sitename string) bool {
	if h.SitesAll {
		return true
	}
	for _, s := range h.Sites {
		if s == sitename {
			return true
		}
	}
	return false
}

// TriggerMatches reports whether path (query stripped) is the trigger or a subpath.
// Uses SanitizeTriggerPath so tailer and compiler agree on the effective prefix (W3).
func (h HoneypotConfig) TriggerMatches(path string) bool {
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	trigger := effectiveTriggerPath(h)
	if path == trigger {
		return true
	}
	return trigger != "" && strings.HasPrefix(path, trigger+"/")
}

// UAHeaderFor returns site.ua_header, then honeypot.ua_header, then User-Agent.
func (h HoneypotConfig) UAHeaderFor(site *SiteConfig) string {
	if site != nil && site.Honeypot != nil && strings.TrimSpace(site.Honeypot.UAHeader) != "" {
		return site.Honeypot.UAHeader
	}
	if strings.TrimSpace(h.UAHeader) != "" {
		return h.UAHeader
	}
	return defaultHoneypotUAHeader
}

func decodeHoneypot(n *yaml.Node, bag *IssueBag) *HoneypotConfig {
	cfg := DefaultHoneypotConfig()
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "" || n.Value == "null") {
		return &cfg
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "honeypot", Message: "must be a mapping", Code: "honeypot.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return &cfg
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		key := k.Value
		if !honeypotAllowedKeys[key] {
			bag.Add(Issue{
				Path: "honeypot." + key, Message: "unknown key", Code: "honeypot.unknown_key",
				Line: k.Line, Column: k.Column, Received: key, ReceivedKind: "string",
			})
			continue
		}
		switch key {
		case "mode":
			if s, ok := decodeHoneypotMode(v, bag); ok {
				cfg.Mode = s
			}
		case "trigger_path":
			if s, ok := decodeHoneypotTriggerPath(v, bag); ok {
				cfg.TriggerPath = s
			}
		case "sites":
			decodeHoneypotSites(v, &cfg, bag)
		case "ip_source":
			if s, ok := decodeHoneypotIPSource(v, bag); ok {
				cfg.IPSource = s
			}
		case "ua_header":
			if s, ok := decodeUAHeader(v, "honeypot.ua_header", "honeypot.ua_header", bag); ok {
				cfg.UAHeader = s
			}
		case "retain_days":
			if n, ok := decodeHoneypotRetainDays(v, bag); ok {
				cfg.RetainDays = n
			}
		}
	}
	return &cfg
}

func decodeHoneypotMode(n *yaml.Node, bag *IssueBag) (string, bool) {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: "honeypot.mode", Message: "must be a string", Code: "honeypot.mode_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return "", false
	}
	switch n.Value {
	case "block", "observe":
		return n.Value, true
	default:
		bag.Add(Issue{
			Path: "honeypot.mode", Message: "mode must be block or observe", Code: "honeypot.mode_value",
			Received: n.Value, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return "", false
	}
}

func decodeHoneypotTriggerPath(n *yaml.Node, bag *IssueBag) (string, bool) {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: "honeypot.trigger_path", Message: "must be a string", Code: "honeypot.trigger_path_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return "", false
	}
	raw := n.Value
	if !validTriggerPath(raw) {
		bag.Add(Issue{
			Path:     "honeypot.trigger_path",
			Message:  "must start with '/', not be '/', and contain no whitespace, '*', '{', '}', or '..'",
			Code:     "honeypot.trigger_path_invalid",
			Received: raw, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return "", false
	}
	return raw, true
}

func validTriggerPath(s string) bool {
	if !strings.HasPrefix(s, "/") || s == "/" {
		return false
	}
	if strings.Contains(s, "..") {
		return false
	}
	for _, r := range s {
		if unicode.IsSpace(r) || r == '*' || r == '{' || r == '}' {
			return false
		}
	}
	return true
}

func decodeHoneypotSites(n *yaml.Node, cfg *HoneypotConfig, bag *IssueBag) {
	if n.Kind == yaml.ScalarNode {
		if n.Value == "all" {
			cfg.SitesAll = true
			cfg.Sites = nil
			return
		}
		bag.Add(Issue{
			Path: "honeypot.sites", Message: `must be "all" or a list of sitenames`,
			Code: "honeypot.sites_type", Received: n.Value, ReceivedKind: "string",
			Line: n.Line, Column: n.Column,
		})
		return
	}
	if n.Kind != yaml.SequenceNode {
		bag.Add(Issue{
			Path: "honeypot.sites", Message: `must be "all" or a list of sitenames`,
			Code: "honeypot.sites_type", Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return
	}
	cfg.SitesAll = false
	out := make([]string, 0, len(n.Content))
	seen := map[string]bool{}
	for i, c := range n.Content {
		path := fmt.Sprintf("honeypot.sites[%d]", i)
		if c.Kind != yaml.ScalarNode {
			bag.Add(Issue{
				Path: path, Message: "must be a sitename string", Code: "honeypot.sites_item_type",
				Line: c.Line, Column: c.Column, ReceivedKind: kindName(c),
			})
			continue
		}
		name := c.Value
		if seen[name] {
			bag.Add(Issue{
				Path: path, Message: fmt.Sprintf("sitename %q is duplicated", name),
				Code: "honeypot.sites_dup", Received: name, ReceivedKind: "string",
				Line: c.Line, Column: c.Column,
			})
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	cfg.Sites = out
}

func decodeHoneypotIPSource(n *yaml.Node, bag *IssueBag) (string, bool) {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: "honeypot.ip_source", Message: "must be a string", Code: "honeypot.ip_source_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return "", false
	}
	switch n.Value {
	case "remote_ip", "client_ip":
		return n.Value, true
	default:
		bag.Add(Issue{
			Path: "honeypot.ip_source", Message: "must be remote_ip or client_ip",
			Code: "honeypot.ip_source_value", Received: n.Value, ReceivedKind: "string",
			Line: n.Line, Column: n.Column,
		})
		return "", false
	}
}

func decodeHoneypotRetainDays(n *yaml.Node, bag *IssueBag) (int, bool) {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: "honeypot.retain_days", Message: "must be an integer", Code: "honeypot.retain_days_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return 0, false
	}
	v, err := strconv.Atoi(n.Value)
	if err != nil {
		bag.Add(Issue{
			Path: "honeypot.retain_days", Message: "must be an integer", Code: "honeypot.retain_days_type",
			Received: n.Value, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return 0, false
	}
	if v < 1 {
		bag.Add(Issue{
			Path: "honeypot.retain_days", Message: "must be an integer >= 1", Code: "honeypot.retain_days_range",
			Received: n.Value, ReceivedKind: "int", Line: n.Line, Column: n.Column,
		})
		return 0, false
	}
	return v, true
}

func decodeUAHeader(n *yaml.Node, path, codePrefix string, bag *IssueBag) (string, bool) {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: path, Message: "must be a string", Code: codePrefix + "_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return "", false
	}
	raw := n.Value
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		bag.Add(Issue{
			Path: path, Message: "must be a non-empty header name", Code: codePrefix + "_empty",
			Received: raw, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return "", false
	}
	if !isHTTPHeaderToken(trimmed) {
		bag.Add(Issue{
			Path: path, Message: "must be a header token (letters, digits, '-', '_')",
			Code:     codePrefix + "_invalid",
			Received: trimmed, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return "", false
	}
	return trimmed, true
}

func decodeSiteHoneypot(n *yaml.Node, path string, bag *IssueBag) *SiteHoneypot {
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "" || n.Value == "null") {
		return &SiteHoneypot{}
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be a mapping", Code: "sites.honeypot_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	out := &SiteHoneypot{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !siteHoneypotAllowedKeys[k.Value] {
			bag.Add(Issue{
				Path: path + "." + k.Value, Message: "unknown key", Code: "sites.honeypot_unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value, ReceivedKind: "string",
			})
			continue
		}
		if k.Value == "ua_header" {
			if s, ok := decodeUAHeader(v, path+".ua_header", "sites.honeypot_ua_header", bag); ok {
				out.UAHeader = s
			}
		}
	}
	return out
}

func decodeTrustedProxies(n *yaml.Node, bag *IssueBag) *TrustedProxies {
	if n.Kind == yaml.ScalarNode && (n.Tag == "!!null" || n.Value == "" || n.Value == "null") {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "Caddyfile.trusted_proxies", Message: "must be a mapping", Code: "caddyfile.trusted_proxies_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	tp := &TrustedProxies{Strict: true, Headers: DefaultTrustedProxyHeaders()}
	var rangesPresent, headersPresent bool
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !trustedProxiesAllowedKeys[k.Value] {
			bag.Add(Issue{
				Path: "Caddyfile.trusted_proxies." + k.Value, Message: "unknown key",
				Code: "caddyfile.trusted_proxies_unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value, ReceivedKind: "string",
			})
			continue
		}
		switch k.Value {
		case "ranges":
			rangesPresent = true
			tp.Ranges = decodeTrustedProxyRanges(v, bag)
		case "headers":
			headersPresent = true
			tp.Headers = decodeTrustedProxyHeaders(v, bag)
		case "strict":
			if b := decodeTrustedProxiesStrict(v, bag); b != nil {
				tp.Strict = *b
			}
		}
	}
	if !headersPresent {
		tp.Headers = DefaultTrustedProxyHeaders()
	}
	if !rangesPresent || (tp.Ranges != nil && len(tp.Ranges) == 0) {
		bag.Add(Issue{
			Path:    "Caddyfile.trusted_proxies.ranges",
			Message: "ranges must contain at least one CIDR",
			Code:    "caddyfile.trusted_proxies_ranges_empty",
		})
	}
	return tp
}

func decodeTrustedProxiesStrict(n *yaml.Node, bag *IssueBag) *bool {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: "Caddyfile.trusted_proxies.strict", Message: "must be a boolean",
			Code: "caddyfile.trusted_proxies_strict_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	switch n.Value {
	case "true", "True", "yes":
		b := true
		return &b
	case "false", "False", "no":
		b := false
		return &b
	default:
		bag.Add(Issue{
			Path: "Caddyfile.trusted_proxies.strict", Message: "must be a boolean",
			Code:     "caddyfile.trusted_proxies_strict_type",
			Received: n.Value, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return nil
	}
}

func decodeTrustedProxyRanges(n *yaml.Node, bag *IssueBag) []string {
	if n.Kind != yaml.SequenceNode {
		bag.Add(Issue{
			Path: "Caddyfile.trusted_proxies.ranges", Message: "must be a list of CIDR strings",
			Code: "caddyfile.trusted_proxies_ranges_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	out := make([]string, 0, len(n.Content))
	for i, c := range n.Content {
		path := fmt.Sprintf("Caddyfile.trusted_proxies.ranges[%d]", i)
		if c.Kind != yaml.ScalarNode {
			bag.Add(Issue{
				Path: path, Message: "must be a CIDR or address",
				Code: "caddyfile.trusted_proxies_range_invalid",
				Line: c.Line, Column: c.Column, ReceivedKind: kindName(c),
			})
			continue
		}
		p, err := parseTrustedPrefix(c.Value)
		if err != nil {
			bag.Add(Issue{
				Path: path, Message: "must be a CIDR or address",
				Code:     "caddyfile.trusted_proxies_range_invalid",
				Received: c.Value, ReceivedKind: "string", Line: c.Line, Column: c.Column,
			})
			continue
		}
		if p.Bits() == 0 {
			bag.Add(Issue{
				Path: path, Message: "catch-all prefixes 0.0.0.0/0 and ::/0 are not allowed",
				Code:     "caddyfile.trusted_proxies_range_catchall",
				Received: c.Value, ReceivedKind: "string", Line: c.Line, Column: c.Column,
			})
			continue
		}
		out = append(out, p.String())
	}
	return out
}

func parseTrustedPrefix(s string) (netip.Prefix, error) {
	if p, err := netip.ParsePrefix(s); err == nil {
		return p, nil
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

func decodeTrustedProxyHeaders(n *yaml.Node, bag *IssueBag) []string {
	if n.Kind != yaml.SequenceNode {
		bag.Add(Issue{
			Path: "Caddyfile.trusted_proxies.headers", Message: "must be a list of header names",
			Code: "caddyfile.trusted_proxies_headers_type",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	out := make([]string, 0, len(n.Content))
	for i, c := range n.Content {
		path := fmt.Sprintf("Caddyfile.trusted_proxies.headers[%d]", i)
		if c.Kind != yaml.ScalarNode {
			bag.Add(Issue{
				Path: path, Message: "must be a header token",
				Code: "caddyfile.trusted_proxies_header_invalid",
				Line: c.Line, Column: c.Column, ReceivedKind: kindName(c),
			})
			continue
		}
		trimmed := strings.TrimSpace(c.Value)
		if trimmed == "" || !isHTTPHeaderToken(trimmed) {
			bag.Add(Issue{
				Path: path, Message: "must be a header token (letters, digits, '-', '_')",
				Code:     "caddyfile.trusted_proxies_header_invalid",
				Received: c.Value, ReceivedKind: "string", Line: c.Line, Column: c.Column,
			})
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

func validateHoneypot(doc *Document, bag *IssueBag) {
	hp := doc.Honeypot
	if hp == nil {
		cfg := DefaultHoneypotConfig()
		hp = &cfg
	}
	ValidateHoneypotFieldValues(hp, bag)
	sitenames := map[string]bool{}
	for _, s := range doc.Sites {
		if s.Sitename != "" {
			sitenames[s.Sitename] = true
		}
	}
	if !hp.SitesAll {
		for i, name := range hp.Sites {
			if !sitenames[name] {
				bag.Add(Issue{
					Path:    fmt.Sprintf("honeypot.sites[%d]", i),
					Message: fmt.Sprintf("unknown sitename %q", name),
					Code:    "honeypot.sites_unknown", Received: name, ReceivedKind: "string",
				})
			}
		}
	}
	var tp *TrustedProxies
	if doc.Caddyfile != nil {
		tp = doc.Caddyfile.TrustedProxies
	}
	if hp.IPSource == "client_ip" && tp == nil {
		bag.Add(Issue{
			Path:     "honeypot.ip_source",
			Message:  "ip_source: client_ip requires Caddyfile.trusted_proxies",
			Code:     "honeypot.client_ip_requires_trusted_proxies",
			Received: hp.IPSource, ReceivedKind: "string",
		})
	}
	if hp.IPSource == "remote_ip" && tp != nil {
		bag.Add(Issue{
			Path:     "honeypot.ip_source",
			Message:  "ip_source: remote_ip cannot be set together with Caddyfile.trusted_proxies",
			Code:     "honeypot.remote_ip_with_trusted_proxies",
			Received: hp.IPSource, ReceivedKind: "string",
		})
	}
	for i := range doc.Sites {
		s := &doc.Sites[i]
		if s.Honeypot != nil && !hp.Participates(s.Sitename) {
			bag.Add(Issue{
				Path:     fmt.Sprintf("sites[%d].honeypot", i),
				Message:  "sites[].honeypot is only valid on participating sites",
				Code:     "sites.honeypot_not_participating",
				Received: s.Sitename, ReceivedKind: "string",
			})
		}
	}
}
