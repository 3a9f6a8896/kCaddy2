package caddyconfig

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func decodeBoolPtr(n *yaml.Node, path string, bag *IssueBag) *bool {
	if n.Kind != yaml.ScalarNode {
		bag.Add(Issue{
			Path: path, Message: "must be a boolean", Code: "root.bool",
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
			Path: path, Message: "must be a boolean", Code: "root.bool",
			Received: n.Value, ReceivedKind: "string", Line: n.Line, Column: n.Column,
		})
		return nil
	}
}

var caddyfileKeys = map[string]bool{
	"import_folders": true, "filters_templates": true, "matchers_templates": true,
	"headers_template": true, "auto_https": true, "encode": true, "http": true, "respond": true,
	"tls": true, "response_matcher": true, "rewrites": true, "custom_config": true,
	"custom_caddyfile": true, "custom_caddyfile_asset_path": true, "log": true,
	"default_page": true, "reverse_proxy_template": true, "error": true, "handle": true,
	"trusted_proxies": true,
}

func decodeCaddyfile(n *yaml.Node, bag *IssueBag) CaddyfileConfig {
	var cf CaddyfileConfig
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: "Caddyfile", Message: "must be a mapping", Code: "caddyfile.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return cf
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !caddyfileKeys[k.Value] {
			bag.Add(Issue{
				Path: "Caddyfile." + k.Value, Message: "unknown key", Code: "caddyfile.unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value,
			})
			continue
		}
		switch k.Value {
		case "import_folders":
			cf.ImportFolders = decodeStringList(v, "Caddyfile.import_folders", bag)
		case "filters_templates":
			cf.FiltersTemplates = decodeStringList(v, "Caddyfile.filters_templates", bag)
		case "matchers_templates":
			cf.MatchersTemplates = decodeMatchersTemplatesValue(v, "Caddyfile.matchers_templates", bag)
		case "headers_template":
			if v.Kind == yaml.ScalarNode {
				cf.HeadersTemplate = v.Value
			}
		case "auto_https":
			if v.Kind == yaml.ScalarNode {
				cf.AutoHTTPS = v.Value
			}
		case "encode":
			if v.Kind == yaml.ScalarNode {
				cf.Encode = v.Value
			}
		case "response_matcher":
			if v.Kind == yaml.ScalarNode {
				cf.ResponseMatcher = v.Value
			}
		case "custom_config":
			if v.Kind == yaml.ScalarNode {
				cf.CustomConfig = v.Value
			}
		case "custom_caddyfile":
			if v.Kind == yaml.ScalarNode {
				cf.CustomCaddyfile = v.Value
			}
		case "custom_caddyfile_asset_path":
			if v.Kind == yaml.ScalarNode {
				cf.CustomCaddyfileAssetPath = v.Value
			}
		case "default_page":
			if v.Kind == yaml.ScalarNode {
				cf.DefaultPage = v.Value
			}
		case "reverse_proxy_template":
			if v.Kind == yaml.ScalarNode {
				cf.ReverseProxyTemplate = v.Value
			}
		case "tls":
			cf.TLS = yamlNodeToAny(v)
		case "http":
			h := decodeHTTPOptions(v, "Caddyfile.http", bag)
			cf.HTTP = &h
		case "respond":
			r := decodeRespond(v, "Caddyfile.respond", bag)
			cf.Respond = &r
		case "rewrites":
			cf.Rewrites = decodeRewrites(v, "Caddyfile.rewrites", bag)
		case "log":
			l := decodeLog(v, "Caddyfile.log", bag)
			cf.Log = &l
		case "error":
			cf.Error = decodeErrors(v, "Caddyfile.error", bag)
		case "handle":
			cf.Handle = decodeHandles(v, "Caddyfile.handle", bag)
		case "trusted_proxies":
			cf.TrustedProxies = decodeTrustedProxies(v, bag)
		}
	}
	return cf
}

func validateCaddyfile(cf *CaddyfileConfig, bag *IssueBag) {
	ValidateMatchersTemplates(cf.MatchersTemplates, "Caddyfile.matchers_templates", bag)
	for i, folder := range cf.ImportFolders {
		f := strings.Trim(strings.TrimSpace(folder), "/")
		p := fmt.Sprintf("Caddyfile.import_folders[%d]", i)
		if f == "" {
			bag.Add(Issue{Path: p, Message: "cannot be empty", Code: "caddyfile.import_empty"})
			continue
		}
		if strings.Contains(f, "..") {
			bag.Add(Issue{Path: p, Message: "cannot contain '..'", Code: "caddyfile.import_dotdot", Received: folder})
		}
	}
	hasCustom := strings.TrimSpace(cf.CustomCaddyfile) != "" || strings.TrimSpace(cf.CustomCaddyfileAssetPath) != ""
	if len(cf.ImportFolders) == 0 && !hasCustom {
		bag.Add(Issue{
			Path:    "Caddyfile.import_folders",
			Message: "must contain at least one folder (or use custom_caddyfile/custom_caddyfile_asset_path)",
			Code:    "caddyfile.import_required",
		})
	}
	rejectUnsafePath("Caddyfile.custom_caddyfile", cf.CustomCaddyfile, "caddyfile.custom_path", bag)
	rejectUnsafePath("Caddyfile.custom_caddyfile_asset_path", cf.CustomCaddyfileAssetPath, "caddyfile.custom_path", bag)
	validateTLS(cf.TLS, "Caddyfile.tls", bag)
	for i := range cf.Handle {
		validateHandle(fmt.Sprintf("Caddyfile.handle[%d]", i), &cf.Handle[i], bag)
	}
	hasRPT := strings.TrimSpace(cf.ReverseProxyTemplate) != ""
	if hasRPT && strings.TrimSpace(cf.DefaultPage) != "" {
		bag.Add(Issue{Path: "Caddyfile", Message: "cannot set reverse_proxy_template together with default_page", Code: "caddyfile.conflict"})
	}
	if hasRPT && cf.Respond != nil && (cf.Respond.Body != "" || cf.Respond.Code != nil) {
		bag.Add(Issue{Path: "Caddyfile", Message: "cannot set reverse_proxy_template together with respond", Code: "caddyfile.conflict"})
	}
}

func decodeSites(n *yaml.Node, bag *IssueBag) []SiteConfig {
	if n.Kind != yaml.SequenceNode {
		bag.Add(Issue{
			Path: "sites", Message: "must be a list", Code: "sites.kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return nil
	}
	out := make([]SiteConfig, 0, len(n.Content))
	for i, c := range n.Content {
		s, ok := decodeSite(c, fmt.Sprintf("sites[%d]", i), bag)
		if ok {
			out = append(out, s)
		}
	}
	return out
}

var siteKeys = map[string]bool{
	"domains": true, "sitename": true, "group": true, "enable": true, "http": true, "respond": true,
	"encode": true, "root": true, "reverse_proxy_template": true, "handle": true, "headers_template": true,
	"filters_templates": true, "matchers_templates": true, "tls": true, "response_matcher": true,
	"rewrites": true, "custom_config": true, "log": true, "error": true,
	"ja4_upstream_header": true,
	"honeypot":            true,
}

func decodeSite(n *yaml.Node, path string, bag *IssueBag) (SiteConfig, bool) {
	var s SiteConfig
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{
			Path: path, Message: "must be a mapping", Code: "sites.site_kind",
			Line: n.Line, Column: n.Column, ReceivedKind: kindName(n),
		})
		return s, false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !siteKeys[k.Value] {
			bag.Add(Issue{
				Path: path + "." + k.Value, Message: "unknown key", Code: "sites.unknown_key",
				Line: k.Line, Column: k.Column, Received: k.Value,
			})
			continue
		}
		switch k.Value {
		case "domains":
			s.Domains = yamlNodeToAny(v)
		case "sitename":
			if v.Kind == yaml.ScalarNode {
				s.Sitename = v.Value
			}
		case "group":
			if v.Kind == yaml.ScalarNode {
				s.Group = v.Value
			}
		case "encode":
			if v.Kind == yaml.ScalarNode {
				s.Encode = v.Value
			}
		case "headers_template":
			if v.Kind == yaml.ScalarNode {
				s.HeadersTemplate = v.Value
			}
		case "reverse_proxy_template":
			if v.Kind == yaml.ScalarNode {
				s.ReverseProxyTemplate = v.Value
			}
		case "response_matcher":
			if v.Kind == yaml.ScalarNode {
				s.ResponseMatcher = v.Value
			}
		case "custom_config":
			if v.Kind == yaml.ScalarNode {
				s.CustomConfig = v.Value
			}
		case "enable":
			s.Enable = decodeBoolPtr(v, path+".enable", bag)
		case "filters_templates":
			s.FiltersTemplates = decodeStringList(v, path+".filters_templates", bag)
		case "matchers_templates":
			s.MatchersTemplates = decodeMatchersTemplatesValue(v, path+".matchers_templates", bag)
		case "tls":
			s.TLS = yamlNodeToAny(v)
		case "http":
			h := decodeHTTPOptions(v, path+".http", bag)
			s.HTTP = &h
		case "respond":
			r := decodeRespond(v, path+".respond", bag)
			s.Respond = &r
		case "root":
			r := decodeRoot(v, path+".root", bag)
			s.Root = &r
		case "rewrites":
			s.Rewrites = decodeRewrites(v, path+".rewrites", bag)
		case "handle":
			s.Handle = decodeHandles(v, path+".handle", bag)
		case "log":
			l := decodeLog(v, path+".log", bag)
			s.Log = &l
		case "error":
			s.Error = decodeErrors(v, path+".error", bag)
		case "ja4_upstream_header":
			s.JA4UpstreamHeader = decodeJA4UpstreamHeader(v, path+".ja4_upstream_header", bag)
		case "honeypot":
			s.Honeypot = decodeSiteHoneypot(v, path+".honeypot", bag)
		}
	}
	return s, true
}

func validateSite(i int, s *SiteConfig, bag *IssueBag) {
	path := fmt.Sprintf("sites[%d]", i)
	switch d := s.Domains.(type) {
	case string:
		if strings.TrimSpace(d) == "" {
			bag.Add(Issue{Path: path + ".domains", Message: "domains must be a non-empty string", Code: "sites.domains"})
		}
	case []any:
		if len(d) == 0 {
			bag.Add(Issue{Path: path + ".domains", Message: "domains must contain at least one entry", Code: "sites.domains"})
		}
		for j, item := range d {
			str, ok := item.(string)
			if !ok || strings.TrimSpace(str) == "" {
				bag.Add(Issue{Path: fmt.Sprintf("%s.domains[%d]", path, j), Message: "must be a non-empty string", Code: "sites.domains_item"})
			}
		}
	case []string:
		if len(d) == 0 {
			bag.Add(Issue{Path: path + ".domains", Message: "domains must contain at least one entry", Code: "sites.domains"})
		}
	case nil:
		bag.Add(Issue{Path: path + ".domains", Message: "domains is required", Code: "sites.domains"})
	default:
		bag.Add(Issue{Path: path + ".domains", Message: "must be a string or list of strings", Code: "sites.domains_type", ReceivedKind: fmt.Sprintf("%T", s.Domains)})
	}
	if strings.TrimSpace(s.Sitename) == "" {
		bag.Add(Issue{Path: path + ".sitename", Message: "sitename must be a non-empty string", Code: "sites.sitename"})
	}
	if s.Group != "" && strings.TrimSpace(s.Group) == "" {
		bag.Add(Issue{Path: path + ".group", Message: "group must be a non-empty string when set", Code: "sites.group"})
	}
	validateTLS(s.TLS, path+".tls", bag)
	ValidateMatchersTemplates(s.MatchersTemplates, path+".matchers_templates", bag)
	if s.Root != nil {
		validateRoot(path+".root", s.Root, bag)
	}
	for j := range s.Handle {
		validateHandle(fmt.Sprintf("%s.handle[%d]", path, j), &s.Handle[j], bag)
	}
}

func validateTLS(v any, path string, bag *IssueBag) {
	if v == nil {
		return
	}
	switch t := v.(type) {
	case bool:
		if t {
			bag.Add(Issue{Path: path, Message: "tls must be 'internal' or false", Code: "tls.value", Received: "true"})
		}
	case string:
		if t != "internal" {
			bag.Add(Issue{Path: path, Message: "tls must be 'internal' or false", Code: "tls.value", Received: t})
		}
	default:
		bag.Add(Issue{Path: path, Message: "tls must be 'internal' or false", Code: "tls.type", ReceivedKind: fmt.Sprintf("%T", v)})
	}
}

func decodeHandles(n *yaml.Node, path string, bag *IssueBag) []HandleDef {
	if n.Kind != yaml.SequenceNode {
		bag.Add(Issue{Path: path, Message: "must be a list", Code: "handle.kind", Line: n.Line, Column: n.Column, ReceivedKind: kindName(n)})
		return nil
	}
	out := make([]HandleDef, 0, len(n.Content))
	for i, c := range n.Content {
		h, ok := decodeHandle(c, fmt.Sprintf("%s[%d]", path, i), bag)
		if ok {
			out = append(out, h)
		}
	}
	return out
}

var handleKeys = map[string]bool{
	"mode": true, "matcher": true, "root": true, "reverse_proxy_template": true, "rewrites": true,
	"respond": true, "custom_config": true, "matchers_templates": true, "headers_template": true, "error": true,
}

func decodeHandle(n *yaml.Node, path string, bag *IssueBag) (HandleDef, bool) {
	var h HandleDef
	h.Mode = "none"
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{Path: path, Message: "must be a mapping", Code: "handle.kind", Line: n.Line, Column: n.Column, ReceivedKind: kindName(n)})
		return h, false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !handleKeys[k.Value] {
			bag.Add(Issue{Path: path + "." + k.Value, Message: "unknown key", Code: "handle.unknown_key", Line: k.Line, Column: k.Column, Received: k.Value})
			continue
		}
		switch k.Value {
		case "mode":
			if v.Kind == yaml.ScalarNode {
				h.Mode = v.Value
			}
		case "matcher":
			h.Matcher = yamlNodeToAny(v)
		case "reverse_proxy_template":
			if v.Kind == yaml.ScalarNode {
				h.ReverseProxyTemplate = v.Value
			}
		case "headers_template":
			if v.Kind == yaml.ScalarNode {
				h.HeadersTemplate = v.Value
			}
		case "custom_config":
			if v.Kind == yaml.ScalarNode {
				h.CustomConfig = v.Value
			}
		case "matchers_templates":
			h.MatchersTemplates = decodeMatchersTemplatesValue(v, path+".matchers_templates", bag)
		case "root":
			r := decodeRoot(v, path+".root", bag)
			h.Root = &r
		case "respond":
			r := decodeRespond(v, path+".respond", bag)
			h.Respond = &r
		case "rewrites":
			h.Rewrites = decodeRewrites(v, path+".rewrites", bag)
		case "error":
			h.Error = decodeErrors(v, path+".error", bag)
		}
	}
	return h, true
}

func validateHandle(path string, h *HandleDef, bag *IssueBag) {
	if h.Mode != "none" && h.Mode != "path" && h.Mode != "errors" {
		bag.Add(Issue{Path: path + ".mode", Message: "mode must be none, path, or errors", Code: "handle.mode", Received: h.Mode})
	}
	ValidateMatchersTemplates(h.MatchersTemplates, path+".matchers_templates", bag)
	if h.HeadersTemplate != "" && strings.TrimSpace(h.HeadersTemplate) == "" {
		bag.Add(Issue{Path: path + ".headers_template", Message: "must be a non-empty string when set", Code: "handle.headers_template"})
	}
	if h.Root != nil {
		validateRoot(path+".root", h.Root, bag)
	}
}

var rootBlockKeys = map[string]bool{"matcher": true, "path": true, "file_server": true, "rewrites": true, "custom_config": true, "error": true}

func decodeRoot(n *yaml.Node, path string, bag *IssueBag) RootOptions {
	var r RootOptions
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{Path: path, Message: "must be a mapping", Code: "root.kind", Line: n.Line, Column: n.Column, ReceivedKind: kindName(n)})
		return r
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !rootBlockKeys[k.Value] {
			bag.Add(Issue{Path: path + "." + k.Value, Message: "unknown key", Code: "root.unknown_key", Line: k.Line, Column: k.Column, Received: k.Value})
			continue
		}
		switch k.Value {
		case "matcher":
			if v.Kind == yaml.ScalarNode {
				r.Matcher = v.Value
			}
		case "path":
			if v.Kind == yaml.ScalarNode {
				r.Path = v.Value
			}
		case "custom_config":
			if v.Kind == yaml.ScalarNode {
				r.CustomConfig = v.Value
			}
		case "file_server":
			r.FileServer = decodeBoolPtr(v, path+".file_server", bag)
		case "rewrites":
			r.Rewrites = decodeRewrites(v, path+".rewrites", bag)
		case "error":
			r.Error = decodeErrors(v, path+".error", bag)
		}
	}
	return r
}

func validateRoot(path string, r *RootOptions, bag *IssueBag) {
	if strings.TrimSpace(r.Path) == "" {
		bag.Add(Issue{Path: path + ".path", Message: "path must be a non-empty string", Code: "root.path"})
	}
}

var rewriteKeys = map[string]bool{"matcher": true, "rewrite_to": true}

func decodeRewrites(n *yaml.Node, path string, bag *IssueBag) []RewriteItem {
	if n.Kind != yaml.SequenceNode {
		bag.Add(Issue{Path: path, Message: "must be a list", Code: "rewrite.kind", Line: n.Line, Column: n.Column, ReceivedKind: kindName(n)})
		return nil
	}
	out := make([]RewriteItem, 0, len(n.Content))
	for i, c := range n.Content {
		cp := fmt.Sprintf("%s[%d]", path, i)
		if c.Kind != yaml.MappingNode {
			bag.Add(Issue{Path: cp, Message: "must be a mapping", Code: "rewrite.kind", Line: c.Line, Column: c.Column})
			continue
		}
		var item RewriteItem
		for j := 0; j+1 < len(c.Content); j += 2 {
			k, v := c.Content[j], c.Content[j+1]
			if !rewriteKeys[k.Value] {
				bag.Add(Issue{Path: cp + "." + k.Value, Message: "unknown key", Code: "rewrite.unknown_key", Received: k.Value})
				continue
			}
			if k.Value == "matcher" && v.Kind == yaml.ScalarNode {
				item.Matcher = v.Value
			}
			if k.Value == "rewrite_to" && v.Kind == yaml.ScalarNode {
				item.RewriteTo = v.Value
			}
		}
		if strings.TrimSpace(item.RewriteTo) == "" {
			bag.Add(Issue{Path: cp + ".rewrite_to", Message: "rewrite_to must be a non-empty string", Code: "rewrite.to"})
		}
		out = append(out, item)
	}
	return out
}

var httpKeys = map[string]bool{"http": true, "https": true, "http_port": true, "https_port": true}

func decodeHTTPOptions(n *yaml.Node, path string, bag *IssueBag) HttpOptions {
	var h HttpOptions
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{Path: path, Message: "must be a mapping", Code: "http.kind", Line: n.Line, Column: n.Column, ReceivedKind: kindName(n)})
		return h
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !httpKeys[k.Value] {
			bag.Add(Issue{Path: path + "." + k.Value, Message: "unknown key", Code: "http.unknown_key", Received: k.Value})
			continue
		}
		switch k.Value {
		case "http":
			h.HTTP = decodeBoolPtr(v, path+".http", bag)
		case "https":
			h.HTTPS = decodeBoolPtr(v, path+".https", bag)
		case "http_port", "https_port":
			if v.Kind == yaml.ScalarNode {
				p, err := strconv.Atoi(v.Value)
				if err != nil || p < 1 || p > 65535 {
					bag.Add(Issue{Path: path + "." + k.Value, Message: "must be 1-65535", Code: "http.port", Received: v.Value})
				} else if k.Value == "http_port" {
					h.HTTPPort = &p
				} else {
					h.HTTPSPort = &p
				}
			}
		}
	}
	return h
}

var respondKeys = map[string]bool{"body": true, "code": true}

func decodeRespond(n *yaml.Node, path string, bag *IssueBag) RespondOptions {
	var r RespondOptions
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{Path: path, Message: "must be a mapping", Code: "respond.kind", Line: n.Line, Column: n.Column, ReceivedKind: kindName(n)})
		return r
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !respondKeys[k.Value] {
			bag.Add(Issue{Path: path + "." + k.Value, Message: "unknown key", Code: "respond.unknown_key", Received: k.Value})
			continue
		}
		if k.Value == "body" && v.Kind == yaml.ScalarNode {
			r.Body = v.Value
		}
		if k.Value == "code" && v.Kind == yaml.ScalarNode {
			c, err := strconv.Atoi(v.Value)
			if err != nil || c < 100 || c > 599 {
				bag.Add(Issue{Path: path + ".code", Message: "code must be 100-599", Code: "respond.code", Received: v.Value})
			} else {
				r.Code = &c
			}
		}
	}
	return r
}

var logKeys = map[string]bool{
	"logger_name": true, "hostnames": true, "no_hostname": true, "output": true, "auto": true,
	"format": true, "level": true, "include": true, "exclude": true, "custom_config": true,
}

func decodeLog(n *yaml.Node, path string, bag *IssueBag) LogConfig {
	var l LogConfig
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{Path: path, Message: "must be a mapping", Code: "log.kind", Line: n.Line, Column: n.Column, ReceivedKind: kindName(n)})
		return l
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !logKeys[k.Value] {
			bag.Add(Issue{Path: path + "." + k.Value, Message: "unknown key", Code: "log.unknown_key", Received: k.Value})
			continue
		}
		switch k.Value {
		case "logger_name":
			if v.Kind == yaml.ScalarNode {
				l.LoggerName = v.Value
			}
		case "output":
			if v.Kind == yaml.ScalarNode {
				l.Output = v.Value
			}
		case "format":
			if v.Kind == yaml.ScalarNode {
				l.Format = v.Value
			}
		case "level":
			if v.Kind == yaml.ScalarNode {
				l.Level = v.Value
			}
		case "custom_config":
			if v.Kind == yaml.ScalarNode {
				l.CustomConfig = v.Value
			}
		case "no_hostname":
			l.NoHostname = decodeBoolPtr(v, path+".no_hostname", bag)
		case "auto":
			l.Auto = decodeBoolPtr(v, path+".auto", bag)
		case "hostnames":
			l.Hostnames = decodeStringList(v, path+".hostnames", bag)
		case "include":
			l.Include = decodeStringList(v, path+".include", bag)
		case "exclude":
			l.Exclude = decodeStringList(v, path+".exclude", bag)
		}
	}
	return l
}

func decodeErrors(n *yaml.Node, path string, bag *IssueBag) []StandaloneError {
	nodes := []*yaml.Node{}
	switch n.Kind {
	case yaml.MappingNode:
		nodes = []*yaml.Node{n}
	case yaml.SequenceNode:
		nodes = n.Content
	default:
		bag.Add(Issue{Path: path, Message: "must be an object or list", Code: "error.kind", Line: n.Line, Column: n.Column, ReceivedKind: kindName(n)})
		return nil
	}
	out := make([]StandaloneError, 0, len(nodes))
	for i, c := range nodes {
		cp := path
		if n.Kind == yaml.SequenceNode {
			cp = fmt.Sprintf("%s[%d]", path, i)
		}
		e := decodeOneError(c, cp, bag)
		out = append(out, e)
	}
	return out
}

var errorKeys = map[string]bool{"message": true, "status": true, "matcher": true}

func decodeOneError(n *yaml.Node, path string, bag *IssueBag) StandaloneError {
	var e StandaloneError
	e.Set = true
	if n.Kind != yaml.MappingNode {
		bag.Add(Issue{Path: path, Message: "must be a mapping", Code: "error.kind", Line: n.Line, Column: n.Column})
		return e
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !errorKeys[k.Value] {
			bag.Add(Issue{Path: path + "." + k.Value, Message: "unknown key", Code: "error.unknown_key", Received: k.Value})
			continue
		}
		switch k.Value {
		case "message":
			if v.Kind == yaml.ScalarNode {
				e.Message = v.Value
			}
		case "matcher":
			if v.Kind == yaml.ScalarNode {
				e.Matcher = v.Value
			}
		case "status":
			if v.Kind == yaml.ScalarNode {
				st, err := strconv.Atoi(v.Value)
				if err != nil || st < 100 || st > 599 {
					bag.Add(Issue{Path: path + ".status", Message: "error.status must be 100-599", Code: "error.status", Received: v.Value})
				} else {
					e.Status = st
				}
			}
		}
	}
	if e.Status < 100 || e.Status > 599 {
		bag.Add(Issue{Path: path + ".status", Message: "error.status must be 100-599", Code: "error.status"})
	}
	return e
}

func validateReferences(doc *Document, bag *IssueBag) {
	headers := map[string]bool{}
	for k := range doc.Headers {
		headers[k] = true
	}
	filters := map[string]bool{}
	for k := range doc.Filters {
		filters[k] = true
	}
	matchers := map[string]bool{}
	for k := range doc.Matchers {
		matchers[k] = true
	}
	rpx := map[string]bool{}
	for k := range doc.ReverseProxies {
		rpx[k] = true
	}

	checkMatchers := func(mt any, ctx string) {
		arr, ok := mt.([]string)
		if !ok {
			return
		}
		for _, name := range arr {
			t := strings.TrimSpace(name)
			if t == "" || t == "*" || strings.Contains(t, "*") || strings.Contains(t, "?") {
				continue
			}
			if !matchers[t] {
				bag.Add(Issue{
					Path: ctx + ".matchers_templates", Message: fmt.Sprintf("references unknown matcher profile %q", t),
					Code: "xref.matcher", Received: t, ReceivedKind: "string",
				})
			}
		}
	}
	checkRPT := func(name, ctx string) {
		t := strings.TrimSpace(name)
		if t == "" {
			return
		}
		if !rpx[t] {
			bag.Add(Issue{
				Path: ctx + ".reverse_proxy_template", Message: fmt.Sprintf("references unknown helpers.reverse_proxy profile %q", t),
				Code: "xref.rpx", Received: t, ReceivedKind: "string",
			})
		}
	}
	checkBlock := func(headersT string, filtersT []string, mt any, rpt, ctx string) {
		if strings.TrimSpace(headersT) != "" && !headers[headersT] {
			bag.Add(Issue{
				Path: ctx + ".headers_template", Message: fmt.Sprintf("references unknown profile %q", headersT),
				Code: "xref.headers", Received: headersT,
			})
		}
		for _, name := range filtersT {
			if !filters[name] {
				bag.Add(Issue{
					Path: ctx + ".filters_templates", Message: fmt.Sprintf("references unknown filter profile %q", name),
					Code: "xref.filters", Received: name,
				})
			}
		}
		checkMatchers(mt, ctx)
		checkRPT(rpt, ctx)
	}

	if doc.Caddyfile != nil {
		cf := doc.Caddyfile
		checkBlock(cf.HeadersTemplate, cf.FiltersTemplates, cf.MatchersTemplates, cf.ReverseProxyTemplate, "Caddyfile")
		for j, h := range cf.Handle {
			ctx := fmt.Sprintf("Caddyfile.handle[%d]", j)
			checkBlock(h.HeadersTemplate, nil, h.MatchersTemplates, h.ReverseProxyTemplate, ctx)
		}
	}
	seen := map[string]bool{}
	for i, site := range doc.Sites {
		ctx := fmt.Sprintf("sites[%d]", i)
		checkBlock(site.HeadersTemplate, site.FiltersTemplates, site.MatchersTemplates, site.ReverseProxyTemplate, ctx)
		for j, h := range site.Handle {
			hctx := fmt.Sprintf("%s.handle[%d]", ctx, j)
			checkBlock(h.HeadersTemplate, nil, h.MatchersTemplates, h.ReverseProxyTemplate, hctx)
		}
		if site.Sitename != "" {
			if seen[site.Sitename] {
				bag.Add(Issue{
					Path: ctx + ".sitename", Message: fmt.Sprintf("sitename %q is duplicated; sitenames must be unique", site.Sitename),
					Code: "sites.sitename_dup", Received: site.Sitename,
				})
			}
			seen[site.Sitename] = true
		}
	}
}
