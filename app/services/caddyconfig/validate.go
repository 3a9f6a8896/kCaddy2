package caddyconfig

import (
	"fmt"
	"strings"
)

var ipFilterSources = map[string]bool{"remote_ip": true, "client_ip": true}

// Validate appends semantic Issues for the redirector helpers/paths slice onto bag.
func Validate(doc *Document, bag *IssueBag) {
	if doc == nil {
		return
	}
	if doc.Paths != nil {
		validatePaths(doc.Paths, bag)
	}
	if doc.Coraza != nil {
		validateCoraza(doc.Coraza, bag)
	}
	for name, h := range doc.Headers {
		validateHeader(name, h, bag)
	}
	for name, f := range doc.Filters {
		validateFilter(name, f, bag)
		rejectUnsafePath("helpers.filters."+name+".list_file", f.ListFile, "filters.list_file_path", bag)
	}
	validateMatchers(doc, bag)
	validateReverseProxies(doc, bag)
	if doc.Caddyfile != nil {
		validateCaddyfile(doc.Caddyfile, bag)
	}
	for i := range doc.Sites {
		validateSite(i, &doc.Sites[i], bag)
	}
	validateReferences(doc, bag)
	validateHoneypot(doc, bag)
}

func validatePaths(p *PathsConfig, bag *IssueBag) {
	if p.Root != "" {
		r := strings.TrimSpace(p.Root)
		if !strings.HasPrefix(r, "/") {
			bag.Add(Issue{
				Path: "paths.root", Message: "paths.root must be an absolute path",
				Code: "paths.root_absolute", Received: p.Root, ReceivedKind: "string",
			})
		}
	}
	checkSeg := func(field, val string) {
		if val == "" {
			return
		}
		s := strings.Trim(strings.TrimSpace(val), "/")
		if s == "" || strings.Contains(s, "..") || strings.Contains(s, "/") {
			bag.Add(Issue{
				Path:    "paths." + field,
				Message: fmt.Sprintf("paths.%s must be a single path segment (no / or ..)", field),
				Code:    "paths.segment", Received: val, ReceivedKind: "string",
			})
		}
	}
	checkSeg("config_dir", p.ConfigDir)
	checkSeg("www", p.WWW)
	checkSeg("log", p.Log)
	checkSeg("storage", p.Storage)
	checkSeg("assets", p.Assets)
}

func validateHeader(name string, h HeaderProfile, bag *IssueBag) {
	base := "helpers.headers." + name
	for i, item := range h.Set {
		if !isHeaderKV(item) {
			bag.Add(Issue{
				Path:    fmt.Sprintf("%s.set[%d]", base, i),
				Message: "must be a string 'Name: value' (colon-space)",
				Code:    "headers.set_kv", Received: item, ReceivedKind: "string",
			})
		}
	}
	for i, item := range h.Strip {
		if strings.TrimSpace(item) == "" {
			bag.Add(Issue{
				Path:    fmt.Sprintf("%s.strip[%d]", base, i),
				Message: "must be a non-empty string",
				Code:    "headers.strip_empty", Received: item, ReceivedKind: "string",
			})
		}
	}
}

func isHeaderKV(s string) bool {
	return strings.Contains(s, ": ")
}

func validateFilter(name string, f FilterProfile, bag *IssueBag) {
	base := "helpers.filters." + name
	if f.Type != "blacklist" && f.Type != "whitelist" {
		bag.Add(Issue{
			Path: base + ".type", Message: "type must be 'blacklist' or 'whitelist'",
			Code: "filters.type", Received: f.Type, ReceivedKind: "string",
		})
	}
	if f.Kind != "ip" && f.Kind != "ua" {
		bag.Add(Issue{
			Path: base + ".kind", Message: "kind must be 'ip' or 'ua'",
			Code: "filters.kind", Received: f.Kind, ReceivedKind: "string",
		})
	}
	hasList := len(f.List) > 0
	hasFile := strings.TrimSpace(f.ListFile) != ""
	if !hasList && !hasFile {
		bag.Add(Issue{
			Path: base, Message: "must define non-empty 'list' and/or 'list_file'",
			Code: "filters.list_required",
		})
	}
	for i, item := range f.List {
		if strings.TrimSpace(item) == "" {
			bag.Add(Issue{
				Path:    fmt.Sprintf("%s.list[%d]", base, i),
				Message: "must be a non-empty string",
				Code:    "filters.list_item", Received: item, ReceivedKind: "string",
			})
		}
	}
	if f.Kind == "ua" && f.Source != nil {
		bag.Add(Issue{
			Path: base + ".source", Message: "source is only supported when kind is 'ip'",
			Code: "filters.source_ua", ReceivedKind: fmt.Sprintf("%T", f.Source),
		})
	}
	if f.Kind == "ip" && f.Source != nil {
		switch s := f.Source.(type) {
		case string:
			if !ipFilterSources[s] {
				bag.Add(Issue{
					Path: base + ".source", Message: "source must be remote_ip or client_ip",
					Code: "filters.source_value", Received: s, ReceivedKind: "string",
				})
			}
		case []string:
			if len(s) == 0 {
				bag.Add(Issue{
					Path: base + ".source", Message: "source list must be non-empty",
					Code: "filters.source_empty",
				})
			}
			for i, v := range s {
				if !ipFilterSources[v] {
					bag.Add(Issue{
						Path:    fmt.Sprintf("%s.source[%d]", base, i),
						Message: "source must be remote_ip or client_ip",
						Code:    "filters.source_value", Received: v, ReceivedKind: "string",
					})
				}
			}
		}
	}
}
