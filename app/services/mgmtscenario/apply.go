package mgmtscenario

import (
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

func applyPaths(clone *caddyconfig.Document, v any, bag *caddyconfig.IssueBag) {
	fields, ok := asMap(v)
	if !ok {
		bag.Add(overlayIssue("paths", "unknown_key", "paths overlay must be an object"))
		return
	}
	if clone.Paths == nil {
		clone.Paths = &caddyconfig.PathsConfig{}
	}
	p := clone.Paths
	for k, val := range fields {
		if k == "<<" {
			bag.Add(overlayIssue("paths.<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		s, ok := val.(string)
		if !ok {
			bag.Add(overlayIssue("paths."+k, "unknown_key", "must be a string"))
			continue
		}
		switch k {
		case "root":
			p.Root = s
		case "config_dir":
			p.ConfigDir = s
		case "www":
			p.WWW = s
		case "log":
			p.Log = s
		case "storage":
			p.Storage = s
		case "assets":
			p.Assets = s
		default:
			bag.Add(overlayIssue("paths."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyCoraza(clone *caddyconfig.Document, v any, bag *caddyconfig.IssueBag) {
	fields, ok := asMap(v)
	if !ok {
		bag.Add(overlayIssue("coraza", "unknown_key", "coraza overlay must be an object"))
		return
	}
	if clone.Coraza == nil {
		clone.Coraza = &caddyconfig.CorazaConfig{}
	}
	c := clone.Coraza
	for k, val := range fields {
		if k == "<<" {
			bag.Add(overlayIssue("coraza.<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "crs_enabled":
			if b, ok := val.(bool); ok {
				c.CRSEnabled = b
			} else {
				bag.Add(overlayIssue("coraza.crs_enabled", "unknown_key", "must be a boolean"))
			}
		case "request_body_access":
			if b, ok := val.(bool); ok {
				c.RequestBodyAccess = b
			} else {
				bag.Add(overlayIssue("coraza.request_body_access", "unknown_key", "must be a boolean"))
			}
		case "audit_log_parts":
			if s, ok := val.(string); ok {
				c.AuditLogParts = s
			} else {
				bag.Add(overlayIssue("coraza.audit_log_parts", "unknown_key", "must be a string"))
			}
		case "audit_log_relevant_status":
			if s, ok := val.(string); ok {
				c.AuditLogRelevantStatus = s
			}
		case "crs_version_pin":
			if s, ok := val.(string); ok {
				c.CRSVersionPin = s
			}
		case "rotation":
			applyCorazaRotation(&c.Rotation, val, bag)
		case "enabled":
			bag.Add(overlayIssue("coraza.enabled", "unknown_key", "coraza.enabled is not a valid key"))
		default:
			bag.Add(overlayIssue("coraza."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyCorazaRotation(r *caddyconfig.CorazaRotation, v any, bag *caddyconfig.IssueBag) {
	fields, ok := asMap(v)
	if !ok {
		bag.Add(overlayIssue("coraza.rotation", "unknown_key", "must be an object"))
		return
	}
	for k, val := range fields {
		switch k {
		case "max_size_mb":
			if n, ok := asInt(val); ok {
				r.MaxSizeMB = n
			}
		case "keep":
			if n, ok := asInt(val); ok {
				r.Keep = n
			}
		case "retain_days":
			if n, ok := asInt(val); ok {
				r.RetainDays = n
			}
		case "dir_mode":
			if s, ok := val.(string); ok {
				r.DirMode = s
			}
		default:
			bag.Add(overlayIssue("coraza.rotation."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyFingerprints(clone *caddyconfig.Document, v any, bag *caddyconfig.IssueBag) {
	fields, ok := asMap(v)
	if !ok {
		bag.Add(overlayIssue("fingerprints", "unknown_key", "fingerprints overlay must be an object"))
		return
	}
	if clone.Fingerprints == nil {
		clone.Fingerprints = &caddyconfig.FingerprintsConfig{}
	}
	for k, val := range fields {
		if k == "<<" {
			bag.Add(overlayIssue("fingerprints.<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "ja4h":
			if b, ok := val.(bool); ok {
				clone.Fingerprints.JA4H = b
			} else {
				bag.Add(overlayIssue("fingerprints.ja4h", "unknown_key", "must be a boolean"))
			}
		default:
			bag.Add(overlayIssue("fingerprints."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyHoneypot(clone *caddyconfig.Document, v any, bag *caddyconfig.IssueBag) {
	fields, ok := asMap(v)
	if !ok {
		bag.Add(overlayIssue("honeypot", "unknown_key", "honeypot overlay must be an object"))
		return
	}
	if clone.Honeypot == nil {
		cfg := caddyconfig.DefaultHoneypotConfig()
		clone.Honeypot = &cfg
	}
	h := clone.Honeypot
	for k, val := range fields {
		if k == "<<" {
			bag.Add(overlayIssue("honeypot.<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "sites":
			applyHoneypotSites(h, val, bag)
		default:
			var fieldBag caddyconfig.IssueBag
			caddyconfig.ApplyHoneypotOverlayField(h, k, val, &fieldBag)
			for _, iss := range fieldBag.Items() {
				bag.Add(overlayIssue(iss.Path, iss.Code, iss.Message))
			}
		}
	}
}

func applyHoneypotSites(h *caddyconfig.HoneypotConfig, v any, bag *caddyconfig.IssueBag) {
	if s, ok := v.(string); ok {
		if s == "all" {
			h.SitesAll = true
			h.Sites = nil
			return
		}
		bag.Add(overlayIssue("honeypot.sites", "unknown_key", `must be "all" or a list of sitenames`))
		return
	}
	if list, ok := asStringSlice(v); ok {
		h.SitesAll = false
		h.Sites = list
		return
	}
	bag.Add(overlayIssue("honeypot.sites", "unknown_key", `must be "all" or a list of sitenames`))
}

func applyTrustedProxies(dst **caddyconfig.TrustedProxies, v any, bag *caddyconfig.IssueBag) {
	fields, ok := asMap(v)
	if !ok {
		bag.Add(overlayIssue("Caddyfile.trusted_proxies", "unknown_key", "must be an object"))
		return
	}
	if *dst == nil {
		*dst = &caddyconfig.TrustedProxies{
			Strict:  true,
			Headers: caddyconfig.DefaultTrustedProxyHeaders(),
		}
	}
	tp := *dst
	for k, val := range fields {
		if k == "<<" {
			bag.Add(overlayIssue("Caddyfile.trusted_proxies.<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "ranges":
			if s, ok := asStringSlice(val); ok {
				tp.Ranges = s
			} else {
				bag.Add(overlayIssue("Caddyfile.trusted_proxies.ranges", "unknown_key", "must be a list of strings"))
			}
		case "headers":
			if s, ok := asStringSlice(val); ok {
				tp.Headers = s
			} else {
				bag.Add(overlayIssue("Caddyfile.trusted_proxies.headers", "unknown_key", "must be a list of strings"))
			}
		case "strict":
			if b, ok := val.(bool); ok {
				tp.Strict = b
			} else {
				bag.Add(overlayIssue("Caddyfile.trusted_proxies.strict", "unknown_key", "must be a boolean"))
			}
		default:
			bag.Add(overlayIssue("Caddyfile.trusted_proxies."+k, "unknown_key", "unknown key"))
		}
	}
}

func applySiteHoneypot(dst **caddyconfig.SiteHoneypot, v any, bag *caddyconfig.IssueBag) {
	fields, ok := asMap(v)
	if !ok {
		bag.Add(overlayIssue("sites.honeypot", "unknown_key", "must be an object"))
		return
	}
	if *dst == nil {
		*dst = &caddyconfig.SiteHoneypot{}
	}
	hp := *dst
	for k, val := range fields {
		if k == "<<" {
			bag.Add(overlayIssue("sites.honeypot.<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "ua_header":
			if s, ok := val.(string); ok {
				hp.UAHeader = s
			} else {
				bag.Add(overlayIssue("sites.honeypot.ua_header", "unknown_key", "must be a string"))
			}
		default:
			bag.Add(overlayIssue("sites.honeypot."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyHeaderProfile(dst *caddyconfig.HeaderProfile, fields map[string]any, path string, bag *caddyconfig.IssueBag) {
	for k, v := range fields {
		if k == "<<" {
			bag.Add(overlayIssue(path+".<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "set":
			if s, ok := asStringSlice(v); ok {
				dst.Set = s
			} else {
				bag.Add(overlayIssue(path+".set", "unknown_key", "must be a list of strings"))
			}
		case "strip":
			if s, ok := asStringSlice(v); ok {
				dst.Strip = s
			} else {
				bag.Add(overlayIssue(path+".strip", "unknown_key", "must be a list of strings"))
			}
		case "defer":
			if b, ok := v.(bool); ok {
				dst.Defer = boolPtr(b)
			} else {
				bag.Add(overlayIssue(path+".defer", "unknown_key", "must be a boolean"))
			}
		default:
			bag.Add(overlayIssue(path+"."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyFilterProfile(dst *caddyconfig.FilterProfile, fields map[string]any, path string, bag *caddyconfig.IssueBag) {
	for k, v := range fields {
		if k == "<<" {
			bag.Add(overlayIssue(path+".<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "type":
			if s, ok := v.(string); ok {
				dst.Type = s
			}
		case "kind":
			if s, ok := v.(string); ok {
				dst.Kind = s
			}
		case "list":
			if s, ok := asStringSlice(v); ok {
				dst.List = s
			}
		case "list_file":
			if s, ok := v.(string); ok {
				dst.ListFile = s
			}
		case "source":
			dst.Source = v
		default:
			bag.Add(overlayIssue(path+"."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyMatcherProfile(dst *caddyconfig.MatcherProfile, fields map[string]any, path string, bag *caddyconfig.IssueBag) {
	for k, v := range fields {
		if k == "<<" {
			bag.Add(overlayIssue(path+".<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "name":
			if s, ok := v.(string); ok {
				dst.Name = s
			}
		case "clauses":
			if clauses, ok := asClauseSlice(v); ok {
				dst.Clauses = clauses
			} else {
				bag.Add(overlayIssue(path+".clauses", "unknown_key", "must be a list of objects"))
			}
		default:
			bag.Add(overlayIssue(path+"."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyReverseProxy(dst *caddyconfig.ReverseProxy, fields map[string]any, path string, bag *caddyconfig.IssueBag) {
	for k, v := range fields {
		if k == "<<" {
			bag.Add(overlayIssue(path+".<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "matcher":
			if s, ok := v.(string); ok {
				dst.Matcher = s
			}
		case "uri":
			if s, ok := v.(string); ok {
				dst.URI = s
			}
		case "custom_config":
			if s, ok := v.(string); ok {
				dst.CustomConfig = s
			}
		case "matchers_templates":
			dst.MatchersTemplates = v
		case "transport":
			if m, ok := asMap(v); ok {
				if dst.Transport == nil {
					dst.Transport = &caddyconfig.ReverseProxyTransport{}
				}
				applyTransport(dst.Transport, m)
			}
		case "header_up":
			if m, ok := asMap(v); ok {
				if dst.HeaderUp == nil {
					dst.HeaderUp = &caddyconfig.HeaderSetStrip{}
				}
				applyHeaderSetStrip(dst.HeaderUp, m)
			}
		case "header_down":
			if m, ok := asMap(v); ok {
				if dst.HeaderDown == nil {
					dst.HeaderDown = &caddyconfig.HeaderSetStrip{}
				}
				applyHeaderSetStrip(dst.HeaderDown, m)
			}
		case "handle_response":
			if items, ok := v.([]any); ok {
				hrs := make([]caddyconfig.HandleResponseDef, 0, len(items))
				for _, item := range items {
					if m, ok := asMap(item); ok {
						hrs = append(hrs, applyHandleResponse(m))
					}
				}
				dst.HandleResponse = hrs
			}
		default:
			bag.Add(overlayIssue(path+"."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyTransport(dst *caddyconfig.ReverseProxyTransport, fields map[string]any) {
	if s, ok := fields["mode"].(string); ok {
		dst.Mode = s
	}
	if b, ok := fields["tls_insecure_skip_verify"].(bool); ok {
		dst.TLSInsecureSkipVerify = boolPtr(b)
	}
	if s, ok := fields["tls_server_name"].(string); ok {
		dst.TLSServerName = s
	}
	if s, ok := fields["custom_config"].(string); ok {
		dst.CustomConfig = s
	}
}

func applyHeaderSetStrip(dst *caddyconfig.HeaderSetStrip, fields map[string]any) {
	if s, ok := asStringSlice(fields["set"]); ok {
		dst.Set = s
	}
	if s, ok := asStringSlice(fields["strip"]); ok {
		dst.Strip = s
	}
}

func applyHandleResponse(fields map[string]any) caddyconfig.HandleResponseDef {
	hr := caddyconfig.HandleResponseDef{}
	if s, ok := fields["matcher"].(string); ok {
		hr.Matcher = s
	}
	if errMap, ok := asMap(fields["error"]); ok {
		hr.Error.Set = true
		if s, ok := errMap["message"].(string); ok {
			hr.Error.Message = s
		}
		if n, ok := asInt(errMap["status"]); ok {
			hr.Error.Status = n
		}
	}
	return hr
}

func applyCaddyfile(dst *caddyconfig.CaddyfileConfig, fields map[string]any, bag *caddyconfig.IssueBag) {
	for k, v := range fields {
		if k == "<<" {
			bag.Add(overlayIssue("Caddyfile.<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		if owner, ok := keyOwner[k]; ok && owner != api.MainSite {
			bag.Add(overlayIssue(k, "scope.out_of_scope", "key belongs to another section"))
			continue
		}
		switch k {
		case "import_folders":
			if s, ok := asStringSlice(v); ok {
				dst.ImportFolders = s
			}
		case "filters_templates":
			if s, ok := asStringSlice(v); ok {
				dst.FiltersTemplates = s
			}
		case "matchers_templates":
			dst.MatchersTemplates = v
		case "headers_template":
			if s, ok := v.(string); ok {
				dst.HeadersTemplate = s
			}
		case "auto_https":
			if s, ok := v.(string); ok {
				dst.AutoHTTPS = s
			}
		case "encode":
			if s, ok := v.(string); ok {
				dst.Encode = s
			}
		case "response_matcher":
			if s, ok := v.(string); ok {
				dst.ResponseMatcher = s
			}
		case "custom_config":
			if s, ok := v.(string); ok {
				dst.CustomConfig = s
			}
		case "custom_caddyfile":
			if s, ok := v.(string); ok {
				dst.CustomCaddyfile = s
			}
		case "custom_caddyfile_asset_path":
			if s, ok := v.(string); ok {
				dst.CustomCaddyfileAssetPath = s
			}
		case "default_page":
			if s, ok := v.(string); ok {
				dst.DefaultPage = s
			}
		case "reverse_proxy_template":
			if s, ok := v.(string); ok {
				dst.ReverseProxyTemplate = s
			}
		case "http":
			if m, ok := asMap(v); ok {
				dst.HTTP = applyHTTPOptions(m)
			}
		case "respond":
			if m, ok := asMap(v); ok {
				dst.Respond = applyRespond(m)
			}
		case "tls":
			dst.TLS = v
		case "log":
			if m, ok := asMap(v); ok {
				dst.Log = applyLog(m)
			}
		case "rewrites":
			dst.Rewrites = applyRewrites(v)
		case "error":
			dst.Error = applyErrors(v)
		case "handle":
			dst.Handle = applyHandles(v)
		case "trusted_proxies":
			applyTrustedProxies(&dst.TrustedProxies, v, bag)
		case "Caddyfile":
			if m, ok := asMap(v); ok {
				applyCaddyfile(dst, m, bag)
			}
		default:
			bag.Add(overlayIssue("Caddyfile."+k, "unknown_key", "unknown key"))
		}
	}
}

func applySite(dst *caddyconfig.SiteConfig, fields map[string]any, bag *caddyconfig.IssueBag) {
	for k, v := range fields {
		if k == "<<" {
			bag.Add(overlayIssue("sites.<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		switch k {
		case "enabled":
			if b, ok := v.(bool); ok {
				dst.Enable = boolPtr(b)
			}
		case "sitename":
			if s, ok := v.(string); ok {
				dst.Sitename = s
			}
		case "domains":
			dst.Domains = v
		case "group":
			if s, ok := v.(string); ok {
				dst.Group = s
			}
		case "encode":
			if s, ok := v.(string); ok {
				dst.Encode = s
			}
		case "headers_template":
			if s, ok := v.(string); ok {
				dst.HeadersTemplate = s
			}
		case "filters_templates":
			if s, ok := asStringSlice(v); ok {
				dst.FiltersTemplates = s
			}
		case "matchers_templates":
			dst.MatchersTemplates = v
		case "reverse_proxy_template":
			if s, ok := v.(string); ok {
				dst.ReverseProxyTemplate = s
			}
		case "response_matcher":
			if s, ok := v.(string); ok {
				dst.ResponseMatcher = s
			}
		case "custom_config":
			if s, ok := v.(string); ok {
				dst.CustomConfig = s
			}
		case "ja4_upstream_header":
			if s, ok := v.(string); ok {
				dst.JA4UpstreamHeader = s
			}
		case "honeypot":
			applySiteHoneypot(&dst.Honeypot, v, bag)
		case "http":
			if m, ok := asMap(v); ok {
				dst.HTTP = applyHTTPOptions(m)
			}
		case "respond":
			if m, ok := asMap(v); ok {
				dst.Respond = applyRespond(m)
			}
		case "root":
			if m, ok := asMap(v); ok {
				dst.Root = applyRoot(m)
			}
		case "tls":
			dst.TLS = v
		case "log":
			if m, ok := asMap(v); ok {
				dst.Log = applyLog(m)
			}
		case "rewrites":
			dst.Rewrites = applyRewrites(v)
		case "error":
			dst.Error = applyErrors(v)
		case "handle":
			dst.Handle = applyHandles(v)
		default:
			bag.Add(overlayIssue("sites."+k, "unknown_key", "unknown key"))
		}
	}
}

func applyHTTPOptions(fields map[string]any) *caddyconfig.HttpOptions {
	h := &caddyconfig.HttpOptions{}
	if b, ok := fields["http"].(bool); ok {
		h.HTTP = boolPtr(b)
	}
	if b, ok := fields["https"].(bool); ok {
		h.HTTPS = boolPtr(b)
	}
	if n, ok := asInt(fields["http_port"]); ok {
		h.HTTPPort = &n
	}
	if n, ok := asInt(fields["https_port"]); ok {
		h.HTTPSPort = &n
	}
	return h
}

func applyRespond(fields map[string]any) *caddyconfig.RespondOptions {
	r := &caddyconfig.RespondOptions{}
	if s, ok := fields["body"].(string); ok {
		r.Body = s
	}
	if n, ok := asInt(fields["code"]); ok {
		r.Code = &n
	}
	return r
}

func applyRoot(fields map[string]any) *caddyconfig.RootOptions {
	r := &caddyconfig.RootOptions{}
	if s, ok := fields["matcher"].(string); ok {
		r.Matcher = s
	}
	if s, ok := fields["path"].(string); ok {
		r.Path = s
	}
	if b, ok := fields["file_server"].(bool); ok {
		r.FileServer = boolPtr(b)
	}
	if s, ok := fields["custom_config"].(string); ok {
		r.CustomConfig = s
	}
	r.Rewrites = applyRewrites(fields["rewrites"])
	r.Error = applyErrors(fields["error"])
	return r
}

func applyLog(fields map[string]any) *caddyconfig.LogConfig {
	l := &caddyconfig.LogConfig{}
	if s, ok := fields["logger_name"].(string); ok {
		l.LoggerName = s
	}
	if s, ok := asStringSlice(fields["hostnames"]); ok {
		l.Hostnames = s
	}
	if b, ok := fields["no_hostname"].(bool); ok {
		l.NoHostname = boolPtr(b)
	}
	if s, ok := fields["output"].(string); ok {
		l.Output = s
	}
	if b, ok := fields["auto"].(bool); ok {
		l.Auto = boolPtr(b)
	}
	if s, ok := fields["format"].(string); ok {
		l.Format = s
	}
	if s, ok := fields["level"].(string); ok {
		l.Level = s
	}
	if s, ok := asStringSlice(fields["include"]); ok {
		l.Include = s
	}
	if s, ok := asStringSlice(fields["exclude"]); ok {
		l.Exclude = s
	}
	if s, ok := fields["custom_config"].(string); ok {
		l.CustomConfig = s
	}
	return l
}

func applyRewrites(v any) []caddyconfig.RewriteItem {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]caddyconfig.RewriteItem, 0, len(items))
	for _, item := range items {
		m, ok := asMap(item)
		if !ok {
			continue
		}
		rw := caddyconfig.RewriteItem{}
		if s, ok := m["matcher"].(string); ok {
			rw.Matcher = s
		}
		if s, ok := m["rewrite_to"].(string); ok {
			rw.RewriteTo = s
		}
		out = append(out, rw)
	}
	return out
}

func applyErrors(v any) []caddyconfig.StandaloneError {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]caddyconfig.StandaloneError, 0, len(items))
	for _, item := range items {
		m, ok := asMap(item)
		if !ok {
			continue
		}
		e := caddyconfig.StandaloneError{Set: true}
		if s, ok := m["message"].(string); ok {
			e.Message = s
		}
		if n, ok := asInt(m["status"]); ok {
			e.Status = n
		}
		if s, ok := m["matcher"].(string); ok {
			e.Matcher = s
		}
		out = append(out, e)
	}
	return out
}

func applyHandles(v any) []caddyconfig.HandleDef {
	items, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]caddyconfig.HandleDef, 0, len(items))
	for _, item := range items {
		m, ok := asMap(item)
		if !ok {
			continue
		}
		h := caddyconfig.HandleDef{}
		if s, ok := m["mode"].(string); ok {
			h.Mode = s
		}
		h.Matcher = m["matcher"]
		if root, ok := asMap(m["root"]); ok {
			h.Root = applyRoot(root)
		}
		if s, ok := m["reverse_proxy_template"].(string); ok {
			h.ReverseProxyTemplate = s
		}
		h.Rewrites = applyRewrites(m["rewrites"])
		if resp, ok := asMap(m["respond"]); ok {
			h.Respond = applyRespond(resp)
		}
		if s, ok := m["custom_config"].(string); ok {
			h.CustomConfig = s
		}
		h.MatchersTemplates = m["matchers_templates"]
		if s, ok := m["headers_template"].(string); ok {
			h.HeadersTemplate = s
		}
		h.Error = applyErrors(m["error"])
		out = append(out, h)
	}
	return out
}

func asMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

func asStringSlice(v any) ([]string, bool) {
	switch s := v.(type) {
	case []string:
		return append([]string(nil), s...), true
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			str, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, str)
		}
		return out, true
	default:
		return nil, false
	}
}

func asClauseSlice(v any) ([]map[string]any, bool) {
	items, ok := v.([]any)
	if !ok {
		if typed, ok := v.([]map[string]any); ok {
			return typed, true
		}
		return nil, false
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		m, ok := asMap(item)
		if !ok {
			return nil, false
		}
		out = append(out, m)
	}
	return out, true
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}
