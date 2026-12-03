package mgmtscenario

import (
	"sort"
	"strconv"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
)

func fillComponents(out *api.MgmtScenarioDetail, doc *caddyconfig.Document) {
	if doc == nil {
		return
	}
	out.Components.GlobalSettings = []api.MgmtComponent{
		component(api.GlobalSettings, "default", "default", true, globalSettingsPayload(doc)),
	}
	if doc.Caddyfile != nil {
		out.Components.MainSite = []api.MgmtComponent{
			component(api.MainSite, "default", "default", true, caddyfilePayload(doc.Caddyfile)),
		}
	}
	out.Components.ReverseProxy = helperComponents(api.ReverseProxy, doc.ReverseProxies, reverseProxyPayload)
	out.Components.ResponseHeaders = helperComponents(api.ResponseHeaders, doc.Headers, headerProfilePayload)
	out.Components.Filters = helperComponents(api.Filters, doc.Filters, filterProfilePayload)
	out.Components.Matchers = helperComponents(api.Matchers, doc.Matchers, matcherProfilePayload)
	out.Components.Site = siteComponents(doc.Sites)
}

func component(section api.MgmtComponentSection, name, identity string, enabled bool, payload map[string]any) api.MgmtComponent {
	if payload == nil {
		payload = map[string]any{}
	}
	return api.MgmtComponent{
		Id:      ComponentID(string(section), identity),
		Section: section,
		Name:    name,
		Enabled: enabled,
		Payload: payload,
	}
}

func helperComponents[T any](section api.MgmtComponentSection, m map[string]T, payload func(T) map[string]any) []api.MgmtComponent {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]api.MgmtComponent, 0, len(names))
	for _, name := range names {
		out = append(out, component(section, name, name, true, payload(m[name])))
	}
	return out
}

func siteComponents(sites []caddyconfig.SiteConfig) []api.MgmtComponent {
	out := make([]api.MgmtComponent, 0, len(sites))
	for i, s := range sites {
		enabled := s.Enable == nil || *s.Enable
		identity := siteIdentity(i, s.Sitename)
		out = append(out, component(api.Site, s.Sitename, identity, enabled, sitePayload(s, enabled)))
	}
	return out
}

func siteIdentity(index int, sitename string) string {
	return strconv.Itoa(index) + ":" + sitename
}
