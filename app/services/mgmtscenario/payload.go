package mgmtscenario

import "github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"

func globalSettingsPayload(doc *caddyconfig.Document) map[string]any {
	out := map[string]any{}
	if doc.Paths != nil {
		out["paths"] = pathsPayload(doc.Paths)
	}
	if doc.Coraza != nil {
		out["coraza"] = corazaPayload(doc.Coraza)
	}
	if doc.Fingerprints != nil {
		out["fingerprints"] = fingerprintsPayload(doc.Fingerprints)
	}
	if doc.Honeypot != nil {
		out["honeypot"] = honeypotPayload(doc.Honeypot)
	}
	if doc.ForceRebuild != nil {
		out["force_rebuild"] = *doc.ForceRebuild
	}
	return out
}

func pathsPayload(p *caddyconfig.PathsConfig) map[string]any {
	out := map[string]any{}
	putStr(out, "root", p.Root)
	putStr(out, "config_dir", p.ConfigDir)
	putStr(out, "www", p.WWW)
	putStr(out, "log", p.Log)
	putStr(out, "storage", p.Storage)
	putStr(out, "assets", p.Assets)
	return out
}

func corazaPayload(c *caddyconfig.CorazaConfig) map[string]any {
	out := map[string]any{
		"crs_enabled":         c.CRSEnabled,
		"request_body_access": c.RequestBodyAccess,
		"audit_log_parts":     c.AuditLogParts,
		"rotation": map[string]any{
			"max_size_mb": c.Rotation.MaxSizeMB,
			"keep":        c.Rotation.Keep,
			"retain_days": c.Rotation.RetainDays,
			"dir_mode":    c.Rotation.DirMode,
		},
	}
	putStr(out, "audit_log_relevant_status", c.AuditLogRelevantStatus)
	putStr(out, "crs_version_pin", c.CRSVersionPin)
	return out
}

func fingerprintsPayload(f *caddyconfig.FingerprintsConfig) map[string]any {
	return map[string]any{"ja4h": f.JA4H}
}

func honeypotPayload(h *caddyconfig.HoneypotConfig) map[string]any {
	out := map[string]any{
		"mode":         h.Mode,
		"trigger_path": h.TriggerPath,
		"ip_source":    h.IPSource,
		"ua_header":    h.UAHeader,
		"retain_days":  h.RetainDays,
	}
	if h.SitesAll {
		out["sites"] = "all"
	} else if len(h.Sites) > 0 {
		out["sites"] = h.Sites
	}
	return out
}

func trustedProxiesPayload(tp *caddyconfig.TrustedProxies) map[string]any {
	out := map[string]any{"strict": tp.Strict}
	putSlice(out, "ranges", tp.Ranges)
	putSlice(out, "headers", tp.Headers)
	return out
}

func headerProfilePayload(p caddyconfig.HeaderProfile) map[string]any {
	out := map[string]any{}
	putSlice(out, "set", p.Set)
	putSlice(out, "strip", p.Strip)
	if p.Defer != nil {
		out["defer"] = *p.Defer
	}
	return out
}

func filterProfilePayload(p caddyconfig.FilterProfile) map[string]any {
	out := map[string]any{}
	putStr(out, "type", p.Type)
	putStr(out, "kind", p.Kind)
	putSlice(out, "list", p.List)
	putStr(out, "list_file", p.ListFile)
	if p.Source != nil {
		out["source"] = p.Source
	}
	return out
}

func matcherProfilePayload(p caddyconfig.MatcherProfile) map[string]any {
	out := map[string]any{}
	putStr(out, "name", p.Name)
	if len(p.Clauses) > 0 {
		out["clauses"] = p.Clauses
	}
	return out
}

func reverseProxyPayload(p caddyconfig.ReverseProxy) map[string]any {
	out := map[string]any{}
	putStr(out, "matcher", p.Matcher)
	putStr(out, "uri", p.URI)
	if p.Transport != nil {
		out["transport"] = transportPayload(p.Transport)
	}
	if p.HeaderUp != nil {
		out["header_up"] = headerSetStripPayload(p.HeaderUp)
	}
	if p.HeaderDown != nil {
		out["header_down"] = headerSetStripPayload(p.HeaderDown)
	}
	putStr(out, "custom_config", p.CustomConfig)
	if p.MatchersTemplates != nil {
		out["matchers_templates"] = p.MatchersTemplates
	}
	if len(p.HandleResponse) > 0 {
		hrs := make([]any, 0, len(p.HandleResponse))
		for _, hr := range p.HandleResponse {
			hrs = append(hrs, handleResponsePayload(hr))
		}
		out["handle_response"] = hrs
	}
	return out
}

func transportPayload(t *caddyconfig.ReverseProxyTransport) map[string]any {
	out := map[string]any{}
	putStr(out, "mode", t.Mode)
	if t.TLSInsecureSkipVerify != nil {
		out["tls_insecure_skip_verify"] = *t.TLSInsecureSkipVerify
	}
	putStr(out, "tls_server_name", t.TLSServerName)
	putStr(out, "custom_config", t.CustomConfig)
	return out
}

func headerSetStripPayload(h *caddyconfig.HeaderSetStrip) map[string]any {
	out := map[string]any{}
	putSlice(out, "set", h.Set)
	putSlice(out, "strip", h.Strip)
	return out
}

func handleResponsePayload(hr caddyconfig.HandleResponseDef) map[string]any {
	out := map[string]any{}
	putStr(out, "matcher", hr.Matcher)
	if hr.Error.Set {
		errMap := map[string]any{}
		putStr(errMap, "message", hr.Error.Message)
		if hr.Error.Status != 0 {
			errMap["status"] = hr.Error.Status
		}
		out["error"] = errMap
	}
	return out
}

func caddyfilePayload(cf *caddyconfig.CaddyfileConfig) map[string]any {
	out := map[string]any{}
	putSlice(out, "import_folders", cf.ImportFolders)
	putSlice(out, "filters_templates", cf.FiltersTemplates)
	if cf.MatchersTemplates != nil {
		out["matchers_templates"] = cf.MatchersTemplates
	}
	putStr(out, "headers_template", cf.HeadersTemplate)
	putStr(out, "auto_https", cf.AutoHTTPS)
	putStr(out, "encode", cf.Encode)
	if cf.HTTP != nil {
		out["http"] = httpOptionsPayload(cf.HTTP)
	}
	if cf.Respond != nil {
		out["respond"] = respondPayload(cf.Respond)
	}
	if cf.TLS != nil {
		out["tls"] = cf.TLS
	}
	putStr(out, "response_matcher", cf.ResponseMatcher)
	if len(cf.Rewrites) > 0 {
		out["rewrites"] = rewritesPayload(cf.Rewrites)
	}
	putStr(out, "custom_config", cf.CustomConfig)
	putStr(out, "custom_caddyfile", cf.CustomCaddyfile)
	putStr(out, "custom_caddyfile_asset_path", cf.CustomCaddyfileAssetPath)
	if cf.Log != nil {
		out["log"] = logPayload(cf.Log)
	}
	putStr(out, "default_page", cf.DefaultPage)
	putStr(out, "reverse_proxy_template", cf.ReverseProxyTemplate)
	if len(cf.Error) > 0 {
		out["error"] = errorsPayload(cf.Error)
	}
	if len(cf.Handle) > 0 {
		out["handle"] = handlesPayload(cf.Handle)
	}
	if cf.TrustedProxies != nil {
		out["trusted_proxies"] = trustedProxiesPayload(cf.TrustedProxies)
	}
	return out
}

func sitePayload(s caddyconfig.SiteConfig, enabled bool) map[string]any {
	out := map[string]any{"enabled": enabled}
	if s.Domains != nil {
		out["domains"] = s.Domains
	}
	putStr(out, "sitename", s.Sitename)
	putStr(out, "group", s.Group)
	if s.HTTP != nil {
		out["http"] = httpOptionsPayload(s.HTTP)
	}
	if s.Respond != nil {
		out["respond"] = respondPayload(s.Respond)
	}
	putStr(out, "encode", s.Encode)
	if s.Root != nil {
		out["root"] = rootPayload(s.Root)
	}
	putStr(out, "reverse_proxy_template", s.ReverseProxyTemplate)
	if len(s.Handle) > 0 {
		out["handle"] = handlesPayload(s.Handle)
	}
	putStr(out, "headers_template", s.HeadersTemplate)
	putSlice(out, "filters_templates", s.FiltersTemplates)
	if s.MatchersTemplates != nil {
		out["matchers_templates"] = s.MatchersTemplates
	}
	if s.TLS != nil {
		out["tls"] = s.TLS
	}
	putStr(out, "response_matcher", s.ResponseMatcher)
	if len(s.Rewrites) > 0 {
		out["rewrites"] = rewritesPayload(s.Rewrites)
	}
	putStr(out, "custom_config", s.CustomConfig)
	if s.Log != nil {
		out["log"] = logPayload(s.Log)
	}
	if len(s.Error) > 0 {
		out["error"] = errorsPayload(s.Error)
	}
	putStr(out, "ja4_upstream_header", s.JA4UpstreamHeader)
	if s.Honeypot != nil {
		hp := map[string]any{}
		putStr(hp, "ua_header", s.Honeypot.UAHeader)
		out["honeypot"] = hp
	}
	return out
}

func httpOptionsPayload(h *caddyconfig.HttpOptions) map[string]any {
	out := map[string]any{}
	if h.HTTP != nil {
		out["http"] = *h.HTTP
	}
	if h.HTTPS != nil {
		out["https"] = *h.HTTPS
	}
	if h.HTTPPort != nil {
		out["http_port"] = *h.HTTPPort
	}
	if h.HTTPSPort != nil {
		out["https_port"] = *h.HTTPSPort
	}
	return out
}

func respondPayload(r *caddyconfig.RespondOptions) map[string]any {
	out := map[string]any{}
	putStr(out, "body", r.Body)
	if r.Code != nil {
		out["code"] = *r.Code
	}
	return out
}

func rootPayload(r *caddyconfig.RootOptions) map[string]any {
	out := map[string]any{}
	putStr(out, "matcher", r.Matcher)
	putStr(out, "path", r.Path)
	if r.FileServer != nil {
		out["file_server"] = *r.FileServer
	}
	if len(r.Rewrites) > 0 {
		out["rewrites"] = rewritesPayload(r.Rewrites)
	}
	putStr(out, "custom_config", r.CustomConfig)
	if len(r.Error) > 0 {
		out["error"] = errorsPayload(r.Error)
	}
	return out
}

func rewritesPayload(items []caddyconfig.RewriteItem) []any {
	out := make([]any, 0, len(items))
	for _, it := range items {
		m := map[string]any{}
		putStr(m, "matcher", it.Matcher)
		putStr(m, "rewrite_to", it.RewriteTo)
		out = append(out, m)
	}
	return out
}

func handlesPayload(items []caddyconfig.HandleDef) []any {
	out := make([]any, 0, len(items))
	for _, h := range items {
		m := map[string]any{}
		putStr(m, "mode", h.Mode)
		if h.Matcher != nil {
			m["matcher"] = h.Matcher
		}
		if h.Root != nil {
			m["root"] = rootPayload(h.Root)
		}
		putStr(m, "reverse_proxy_template", h.ReverseProxyTemplate)
		if len(h.Rewrites) > 0 {
			m["rewrites"] = rewritesPayload(h.Rewrites)
		}
		if h.Respond != nil {
			m["respond"] = respondPayload(h.Respond)
		}
		putStr(m, "custom_config", h.CustomConfig)
		if h.MatchersTemplates != nil {
			m["matchers_templates"] = h.MatchersTemplates
		}
		putStr(m, "headers_template", h.HeadersTemplate)
		if len(h.Error) > 0 {
			m["error"] = errorsPayload(h.Error)
		}
		out = append(out, m)
	}
	return out
}

func logPayload(l *caddyconfig.LogConfig) map[string]any {
	out := map[string]any{}
	putStr(out, "logger_name", l.LoggerName)
	putSlice(out, "hostnames", l.Hostnames)
	if l.NoHostname != nil {
		out["no_hostname"] = *l.NoHostname
	}
	putStr(out, "output", l.Output)
	if l.Auto != nil {
		out["auto"] = *l.Auto
	}
	putStr(out, "format", l.Format)
	putStr(out, "level", l.Level)
	putSlice(out, "include", l.Include)
	putSlice(out, "exclude", l.Exclude)
	putStr(out, "custom_config", l.CustomConfig)
	return out
}

func errorsPayload(items []caddyconfig.StandaloneError) []any {
	out := make([]any, 0, len(items))
	for _, e := range items {
		m := map[string]any{}
		putStr(m, "message", e.Message)
		if e.Status != 0 {
			m["status"] = e.Status
		}
		putStr(m, "matcher", e.Matcher)
		out = append(out, m)
	}
	return out
}

func putStr(m map[string]any, k, v string) {
	if v != "" {
		m[k] = v
	}
}

func putSlice(m map[string]any, k string, v []string) {
	if len(v) > 0 {
		m[k] = v
	}
}
