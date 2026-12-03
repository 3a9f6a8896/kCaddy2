package mgmtscenario

import (
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

// keyOwner maps YAML/GUI keys that belong to a specific section.
// Payload keys owned by another section are skipped (R12).
var keyOwner = map[string]api.MgmtComponentSection{
	"paths":            api.GlobalSettings,
	"coraza":           api.GlobalSettings,
	"fingerprints":     api.GlobalSettings,
	"honeypot":         api.GlobalSettings,
	"force_rebuild":    api.GlobalSettings,
	"global_settings":  api.GlobalSettings,
	"Caddyfile":        api.MainSite,
	"main_site":        api.MainSite,
	"headers":          api.ResponseHeaders,
	"response_headers": api.ResponseHeaders,
	"filters":          api.Filters,
	"matchers":         api.Matchers,
	"reverse_proxy":    api.ReverseProxy,
	"sites":            api.Site,
	"site":             api.Site,
}

func overlaySection(clone *caddyconfig.Document, section api.MgmtComponentSection, payload map[string]any) []caddyconfig.Issue {
	var bag caddyconfig.IssueBag
	if clone == nil || payload == nil {
		return nil
	}
	ensureMaps(clone)
	switch section {
	case api.GlobalSettings:
		overlayGlobalSettings(clone, payload, &bag)
	case api.MainSite:
		overlayMainSite(clone, payload, &bag)
	case api.ResponseHeaders:
		overlayHelperProfiles(payload, api.ResponseHeaders, &bag, func(name string, fields map[string]any) {
			cur := clone.Headers[name]
			applyHeaderProfile(&cur, fields, "helpers.headers."+name, &bag)
			clone.Headers[name] = cur
		})
	case api.Filters:
		overlayHelperProfiles(payload, api.Filters, &bag, func(name string, fields map[string]any) {
			cur := clone.Filters[name]
			applyFilterProfile(&cur, fields, "helpers.filters."+name, &bag)
			clone.Filters[name] = cur
		})
	case api.Matchers:
		overlayHelperProfiles(payload, api.Matchers, &bag, func(name string, fields map[string]any) {
			cur := clone.Matchers[name]
			applyMatcherProfile(&cur, fields, "helpers.matchers."+name, &bag)
			clone.Matchers[name] = cur
		})
	case api.ReverseProxy:
		overlayHelperProfiles(payload, api.ReverseProxy, &bag, func(name string, fields map[string]any) {
			cur := clone.ReverseProxies[name]
			applyReverseProxy(&cur, fields, "helpers.reverse_proxy."+name, &bag)
			clone.ReverseProxies[name] = cur
		})
	case api.Site:
		overlaySites(clone, payload, &bag)
	}
	return bag.Items()
}

func skipPayloadKey(section api.MgmtComponentSection, key string, bag *caddyconfig.IssueBag) bool {
	if key == "<<" {
		bag.Add(overlayIssue("<<", "unknown_key", "YAML merge key is not allowed"))
		return true
	}
	if key == "helpers" {
		bag.Add(overlayIssue(key, "scope.out_of_scope", "key belongs to another section"))
		return true
	}
	if owner, ok := keyOwner[key]; ok && owner != section {
		bag.Add(overlayIssue(key, "scope.out_of_scope", "key belongs to another section"))
		return true
	}
	return false
}

func overlayHelperProfiles(payload map[string]any, section api.MgmtComponentSection, bag *caddyconfig.IssueBag, apply func(name string, fields map[string]any)) {
	for name, raw := range payload {
		if skipPayloadKey(section, name, bag) {
			continue
		}
		fields, ok := asMap(raw)
		if !ok {
			bag.Add(overlayIssue(name, "unknown_key", "profile overlay must be an object"))
			continue
		}
		apply(name, fields)
	}
}

func overlayGlobalSettings(clone *caddyconfig.Document, payload map[string]any, bag *caddyconfig.IssueBag) {
	for k, v := range payload {
		if skipPayloadKey(api.GlobalSettings, k, bag) {
			continue
		}
		switch k {
		case "paths":
			applyPaths(clone, v, bag)
		case "coraza":
			applyCoraza(clone, v, bag)
		case "fingerprints":
			applyFingerprints(clone, v, bag)
		case "honeypot":
			applyHoneypot(clone, v, bag)
		case "force_rebuild":
			b, ok := v.(bool)
			if !ok {
				bag.Add(overlayIssue("force_rebuild", "unknown_key", "force_rebuild must be a boolean"))
				continue
			}
			clone.ForceRebuild = boolPtr(b)
		default:
			bag.Add(overlayIssue(k, "unknown_key", "unknown key"))
		}
	}
}

func overlayMainSite(clone *caddyconfig.Document, payload map[string]any, bag *caddyconfig.IssueBag) {
	work := payload
	unwrapped := false
	if wrapped, ok := payload["Caddyfile"]; ok {
		if m, isMap := asMap(wrapped); isMap {
			work = m
			unwrapped = true
		}
	}
	if unwrapped {
		for k := range payload {
			if k == "Caddyfile" {
				continue
			}
			_ = skipPayloadKey(api.MainSite, k, bag)
		}
	}
	if clone.Caddyfile == nil {
		clone.Caddyfile = &caddyconfig.CaddyfileConfig{}
	}
	applyCaddyfile(clone.Caddyfile, work, bag)
}

func overlaySites(clone *caddyconfig.Document, payload map[string]any, bag *caddyconfig.IssueBag) {
	for k, v := range payload {
		if k == "<<" {
			bag.Add(overlayIssue("<<", "unknown_key", "YAML merge key is not allowed"))
			continue
		}
		if k == "sites" {
			overlaySitesList(clone, v, bag)
			continue
		}
		if skipPayloadKey(api.Site, k, bag) {
			continue
		}
		fields, ok := asMap(v)
		if !ok {
			bag.Add(overlayIssue(k, "unknown_key", "site overlay must be an object"))
			continue
		}
		mergeSiteByName(clone, k, fields, bag)
	}
}

func overlaySitesList(clone *caddyconfig.Document, v any, bag *caddyconfig.IssueBag) {
	list, ok := v.([]any)
	if !ok {
		bag.Add(overlayIssue("sites", "unknown_key", "sites overlay must be a list or omitted in favor of sitename keys"))
		return
	}
	for _, item := range list {
		fields, ok := asMap(item)
		if !ok {
			bag.Add(overlayIssue("sites", "unknown_key", "sites overlay entries must be objects"))
			continue
		}
		name, _ := fields["sitename"].(string)
		if name == "" {
			bag.Add(overlayIssue("sites", "unknown_key", "sites overlay entry requires sitename"))
			continue
		}
		mergeSiteByName(clone, name, fields, bag)
	}
}

func mergeSiteByName(clone *caddyconfig.Document, name string, fields map[string]any, bag *caddyconfig.IssueBag) {
	idx := -1
	for i := range clone.Sites {
		if clone.Sites[i].Sitename == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		clone.Sites = append(clone.Sites, caddyconfig.SiteConfig{Sitename: name})
		idx = len(clone.Sites) - 1
	}
	applySite(&clone.Sites[idx], fields, bag)
}

func boolPtr(v bool) *bool { return &v }
