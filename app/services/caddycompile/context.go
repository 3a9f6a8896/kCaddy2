package caddycompile

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

// expandMatchersTemplates ports Python expand_matchers_templates (fnmatch globs).
func expandMatchersTemplates(mt any, matchers map[string]caddyconfig.MatcherProfile) []string {
	keysSorted := make([]string, 0, len(matchers))
	for k := range matchers {
		keysSorted = append(keysSorted, k)
	}
	sort.Strings(keysSorted)

	globToKeys := func(pattern string) []string {
		p := strings.TrimSpace(pattern)
		if p == "" {
			return nil
		}
		if p == "*" {
			out := make([]string, len(keysSorted))
			copy(out, keysSorted)
			return out
		}
		var out []string
		for _, k := range keysSorted {
			ok, err := filepath.Match(p, k)
			if err == nil && ok {
				out = append(out, k)
			}
		}
		return out
	}

	switch v := mt.(type) {
	case nil:
		return nil
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		if !strings.ContainsAny(s, "*?") {
			return []string{s}
		}
		return globToKeys(s)
	case []string:
		var out []string
		seen := map[string]bool{}
		for _, x := range v {
			t := strings.TrimSpace(x)
			if t == "" {
				continue
			}
			if !strings.ContainsAny(t, "*?") {
				if _, ok := matchers[t]; !ok {
					continue
				}
				if !seen[t] {
					seen[t] = true
					out = append(out, t)
				}
				continue
			}
			for _, k := range globToKeys(t) {
				if !seen[k] {
					seen[k] = true
					out = append(out, k)
				}
			}
		}
		return out
	case []any:
		strs := make([]string, 0, len(v))
		for _, x := range v {
			if s, ok := x.(string); ok {
				strs = append(strs, s)
			}
		}
		return expandMatchersTemplates(strs, matchers)
	default:
		return nil
	}
}

func orderedFilterNames(names []string, filters map[string]caddyconfig.FilterProfile) []string {
	var wl, bl []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		f, ok := filters[n]
		if !ok {
			continue
		}
		if f.Type == "whitelist" {
			wl = append(wl, n)
		} else {
			bl = append(bl, n)
		}
	}
	return append(wl, bl...)
}

func hasWhitelistFilter(names []string, filters map[string]caddyconfig.FilterProfile) bool {
	for _, n := range names {
		n = strings.TrimSpace(n)
		if f, ok := filters[n]; ok && f.Type == "whitelist" {
			return true
		}
	}
	return false
}

func tlsInternal(v any) any {
	if s, ok := v.(string); ok && s == "internal" {
		return "internal"
	}
	return nil
}

func boolDefault(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func intDefault(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}

func rewritesToMaps(rs []caddyconfig.RewriteItem) []map[string]any {
	out := make([]map[string]any, 0, len(rs))
	for _, r := range rs {
		out = append(out, map[string]any{
			"matcher":    r.Matcher,
			"rewrite_to": r.RewriteTo,
		})
	}
	return out
}

func errorsToMaps(es []caddyconfig.StandaloneError) []map[string]any {
	out := make([]map[string]any, 0, len(es))
	for _, e := range es {
		if !e.Set && e.Status == 0 && e.Message == "" && e.Matcher == "" {
			continue
		}
		m := map[string]any{"status": e.Status}
		if e.Message != "" {
			m["message"] = e.Message
		}
		if e.Matcher != "" {
			m["matcher"] = e.Matcher
		}
		out = append(out, m)
	}
	return out
}

func rootToMap(r *caddyconfig.RootOptions) map[string]any {
	if r == nil {
		return nil
	}
	m := map[string]any{
		"matcher": r.Matcher,
		"path":    r.Path,
	}
	if r.FileServer != nil {
		m["file_server"] = *r.FileServer
	}
	if r.CustomConfig != "" {
		m["custom_config"] = r.CustomConfig
	}
	if len(r.Error) > 0 {
		m["error"] = errorsToMaps(r.Error)
	}
	if len(r.Rewrites) > 0 {
		m["rewrites"] = rewritesToMaps(r.Rewrites)
	}
	return m
}

func normalizeHandleList(handles []caddyconfig.HandleDef, matchers map[string]caddyconfig.MatcherProfile) []map[string]any {
	out := make([]map[string]any, 0, len(handles))
	for _, h := range handles {
		m := map[string]any{
			"mode":    h.Mode,
			"matcher": h.Matcher,
		}
		if h.Root != nil {
			m["root"] = rootToMap(h.Root)
		}
		if h.ReverseProxyTemplate != "" {
			m["reverse_proxy_template"] = strings.TrimSpace(h.ReverseProxyTemplate)
		}
		if len(h.Rewrites) > 0 {
			m["rewrites"] = rewritesToMaps(h.Rewrites)
		}
		if h.Respond != nil {
			if h.Respond.Body != "" {
				m["response_body"] = escapeQuoted(h.Respond.Body)
			}
			if h.Respond.Code != nil {
				m["response_code"] = *h.Respond.Code
			}
		}
		if h.CustomConfig != "" {
			m["custom_config"] = h.CustomConfig
		}
		if h.HeadersTemplate != "" {
			m["headers_template"] = h.HeadersTemplate
		}
		if exp := expandMatchersTemplates(h.MatchersTemplates, matchers); len(exp) > 0 {
			m["matchers_templates"] = exp
		}
		if len(h.Error) > 0 {
			m["error"] = errorsToMaps(h.Error)
		}
		out = append(out, m)
	}
	return out
}

func wildcardBlockOptions(doc *caddyconfig.Document) map[string]any {
	cf := doc.Caddyfile
	if cf == nil {
		return map[string]any{"rewrites": []any{}, "filters_templates": []any{}}
	}
	filters := orderedFilterNames(cf.FiltersTemplates, doc.Filters)
	block := map[string]any{
		"headers_template":       nilIfEmpty(cf.HeadersTemplate),
		"filters_templates":      filters,
		"matchers_templates":     expandMatchersTemplates(cf.MatchersTemplates, doc.Matchers),
		"has_whitelist_filter":   hasWhitelistFilter(cf.FiltersTemplates, doc.Filters),
		"tls":                    tlsInternal(cf.TLS),
		"response_matcher":       nilIfEmpty(cf.ResponseMatcher),
		"rewrites":               rewritesToMaps(cf.Rewrites),
		"default_page":           nilIfEmpty(cf.DefaultPage),
		"reverse_proxy_template": nilIfEmpty(strings.TrimSpace(cf.ReverseProxyTemplate)),
	}
	if cf.Respond != nil {
		if cf.Respond.Body != "" {
			block["response_body"] = escapeQuoted(cf.Respond.Body)
		}
		if cf.Respond.Code != nil {
			block["response_code"] = *cf.Respond.Code
		}
	}
	if len(cf.Error) > 0 {
		block["error"] = errorsToMaps(cf.Error)
	}
	return block
}

func siteBlockOptions(site *caddyconfig.SiteConfig, doc *caddyconfig.Document) map[string]any {
	filters := orderedFilterNames(site.FiltersTemplates, doc.Filters)
	block := map[string]any{
		"headers_template":     nilIfEmpty(site.HeadersTemplate),
		"filters_templates":    filters,
		"matchers_templates":   expandMatchersTemplates(site.MatchersTemplates, doc.Matchers),
		"has_whitelist_filter": hasWhitelistFilter(site.FiltersTemplates, doc.Filters),
		"tls":                  tlsInternal(site.TLS),
		"response_matcher":     nilIfEmpty(site.ResponseMatcher),
		"rewrites":             rewritesToMaps(site.Rewrites),
	}
	return block
}

func nilIfEmpty(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return s
}

func siteDomains(site *caddyconfig.SiteConfig) []string {
	var domains []string
	switch v := site.Domains.(type) {
	case string:
		if s := strings.TrimSpace(v); s != "" {
			domains = append(domains, sanitizeHostToken(s))
		}
	case []string:
		for _, d := range v {
			if s := strings.TrimSpace(d); s != "" {
				domains = append(domains, sanitizeHostToken(s))
			}
		}
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok {
				if t := strings.TrimSpace(s); t != "" {
					domains = append(domains, sanitizeHostToken(t))
				}
			}
		}
	}
	if len(domains) == 0 {
		domains = append(domains, "default")
	}
	return domains
}

func normalizeSiteMap(site *caddyconfig.SiteConfig, doc *caddyconfig.Document) map[string]any {
	httpOn, httpsOn := true, true
	httpPort, httpsPort := 80, 443
	if site.HTTP != nil {
		httpOn = boolDefault(site.HTTP.HTTP, true)
		httpsOn = boolDefault(site.HTTP.HTTPS, true)
		httpPort = intDefault(site.HTTP.HTTPPort, 80)
		httpsPort = intDefault(site.HTTP.HTTPSPort, 443)
	}
	m := map[string]any{
		"sitename":               site.Sitename,
		"group":                  site.Group,
		"http":                   httpOn,
		"https":                  httpsOn,
		"http_port":              httpPort,
		"https_port":             httpsPort,
		"encode":                 site.Encode,
		"reverse_proxy_template": nilIfEmpty(strings.TrimSpace(site.ReverseProxyTemplate)),
		"custom_config":          site.CustomConfig,
		"handle":                 normalizeHandleList(site.Handle, doc.Matchers),
	}
	if site.Respond != nil {
		if site.Respond.Body != "" {
			m["response_body"] = escapeQuoted(site.Respond.Body)
		}
		if site.Respond.Code != nil {
			m["response_code"] = *site.Respond.Code
		}
	}
	if site.Root != nil {
		m["root"] = rootToMap(site.Root)
	}
	if site.Log != nil {
		m["log"] = logToMap(site.Log)
	}
	if len(site.Error) > 0 {
		m["error"] = errorsToMaps(site.Error)
	}
	return m
}

func logToMap(l *caddyconfig.LogConfig) map[string]any {
	if l == nil {
		return nil
	}
	m := map[string]any{
		"logger_name":   l.LoggerName,
		"hostnames":     l.Hostnames,
		"output":        l.Output,
		"format":        l.Format,
		"level":         l.Level,
		"include":       l.Include,
		"exclude":       l.Exclude,
		"custom_config": l.CustomConfig,
	}
	if l.NoHostname != nil {
		m["no_hostname"] = *l.NoHostname
	}
	if l.Auto != nil {
		m["auto"] = *l.Auto
	}
	return m
}

func headerSetStripMap(h *caddyconfig.HeaderSetStrip) map[string]any {
	if h == nil {
		return nil
	}
	strip := make([]string, 0, len(h.Strip))
	for _, n := range h.Strip {
		if s := sanitizeHeaderName(n); s != "" {
			strip = append(strip, s)
		}
	}
	set := make([]string, 0, len(h.Set))
	for _, item := range h.Set {
		name, val, ok := parseHeaderKV(item)
		if !ok {
			continue
		}
		set = append(set, sanitizeHeaderName(name)+": "+escapeQuoted(val))
	}
	return map[string]any{"strip": strip, "set": set}
}

func reverseProxyToMap(rp caddyconfig.ReverseProxy, matchers map[string]caddyconfig.MatcherProfile) map[string]any {
	m := map[string]any{
		"matcher":       rp.Matcher,
		"uri":           rp.URI,
		"custom_config": rp.CustomConfig,
	}
	if exp := expandMatchersTemplates(rp.MatchersTemplates, matchers); len(exp) > 0 {
		m["matchers_templates"] = exp
	}
	if rp.Transport != nil {
		tm := map[string]any{"mode": rp.Transport.Mode}
		if tm["mode"] == "" {
			tm["mode"] = "http"
		}
		if rp.Transport.TLSInsecureSkipVerify != nil {
			tm["tls_insecure_skip_verify"] = *rp.Transport.TLSInsecureSkipVerify
		}
		if rp.Transport.TLSServerName != "" {
			tm["tls_server_name"] = rp.Transport.TLSServerName
		}
		if rp.Transport.CustomConfig != "" {
			tm["custom_config"] = rp.Transport.CustomConfig
		}
		m["transport"] = tm
	}
	if rp.HeaderUp != nil {
		m["header_up"] = headerSetStripMap(rp.HeaderUp)
	}
	if rp.HeaderDown != nil {
		m["header_down"] = headerSetStripMap(rp.HeaderDown)
	}
	if len(rp.HandleResponse) > 0 {
		hrs := make([]map[string]any, 0, len(rp.HandleResponse))
		for _, hr := range rp.HandleResponse {
			entry := map[string]any{"matcher": hr.Matcher}
			if hr.Error.Set || hr.Error.Message != "" || hr.Error.Status != 0 {
				entry["error"] = map[string]any{
					"message": hr.Error.Message,
					"status":  hr.Error.Status,
				}
			}
			hrs = append(hrs, entry)
		}
		m["handle_response"] = hrs
	}
	return m
}

// referencedFilterKeys unions filters_templates from Caddyfile + enabled sites.
func referencedFilterKeys(doc *caddyconfig.Document) []string {
	var order []string
	seen := map[string]bool{}
	add := func(names []string) {
		for _, n := range names {
			n = strings.TrimSpace(n)
			if n == "" || seen[n] {
				continue
			}
			seen[n] = true
			order = append(order, n)
		}
	}
	if doc.Caddyfile != nil {
		add(doc.Caddyfile.FiltersTemplates)
	}
	for i := range doc.Sites {
		s := &doc.Sites[i]
		if s.Enable != nil && !*s.Enable {
			continue
		}
		add(s.FiltersTemplates)
	}
	return order
}
