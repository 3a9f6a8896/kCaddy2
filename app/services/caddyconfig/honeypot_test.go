package caddyconfig_test

import (
	"encoding/json"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const helpersStub = `
helpers:
  headers: {}
  filters: {}
`

func TestDecode_honeypotOmittedUsesDefaults(t *testing.T) {
	data := []byte(helpersStub)
	doc, issues := caddyconfig.Decode(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Honeypot)
	want := caddyconfig.DefaultHoneypotConfig()
	assert.Equal(t, &want, doc.Honeypot)
	assert.Equal(t, "observe", doc.Honeypot.Mode)
	assert.Equal(t, "/honeypot", doc.Honeypot.TriggerPath)
	assert.False(t, doc.Honeypot.SitesAll)
	assert.Empty(t, doc.Honeypot.Sites)
	assert.Equal(t, "remote_ip", doc.Honeypot.IPSource)
	assert.Equal(t, "User-Agent", doc.Honeypot.UAHeader)
	assert.Equal(t, 30, doc.Honeypot.RetainDays)
}

func TestDecodeAndValidate_honeypotIssueCodes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		yaml string
		code string
	}{
		{"kind", helpersStub + "honeypot: []\n", "honeypot.kind"},
		{"unknown_key", helpersStub + "honeypot:\n  foo: 1\n", "honeypot.unknown_key"},
		{"mode_type", helpersStub + "honeypot:\n  mode: [block]\n", "honeypot.mode_type"},
		{"mode_value", helpersStub + "honeypot:\n  mode: off\n", "honeypot.mode_value"},
		{"trigger_path_type", helpersStub + "honeypot:\n  trigger_path: [/x]\n", "honeypot.trigger_path_type"},
		{"trigger_path_invalid", helpersStub + "honeypot:\n  trigger_path: /hp*\n", "honeypot.trigger_path_invalid"},
		{"sites_type", helpersStub + "honeypot:\n  sites: {x: 1}\n", "honeypot.sites_type"},
		{"sites_item_type", helpersStub + "honeypot:\n  sites:\n    - {a: 1}\n", "honeypot.sites_item_type"},
		{"sites_dup", helpersStub + `
honeypot:
  sites: [main, main]
sites:
  - domains: example.com
    sitename: main
`, "honeypot.sites_dup"},
		{"sites_unknown", helpersStub + "honeypot:\n  sites: [nope]\n", "honeypot.sites_unknown"},
		{"ip_source_type", helpersStub + "honeypot:\n  ip_source: [x]\n", "honeypot.ip_source_type"},
		{"ip_source_value", helpersStub + "honeypot:\n  ip_source: header\n", "honeypot.ip_source_value"},
		{"ua_header_type", helpersStub + "honeypot:\n  ua_header: [x]\n", "honeypot.ua_header_type"},
		{"ua_header_empty", helpersStub + "honeypot:\n  ua_header: \"  \"\n", "honeypot.ua_header_empty"},
		{"ua_header_invalid", helpersStub + "honeypot:\n  ua_header: \"User Agent\"\n", "honeypot.ua_header_invalid"},
		{"retain_days_type", helpersStub + "honeypot:\n  retain_days: thirty\n", "honeypot.retain_days_type"},
		{"retain_days_range", helpersStub + "honeypot:\n  retain_days: 0\n", "honeypot.retain_days_range"},
		{"client_ip_requires_trusted_proxies", helpersStub + "honeypot:\n  ip_source: client_ip\n", "honeypot.client_ip_requires_trusted_proxies"},
		{"remote_ip_with_trusted_proxies", helpersStub + `
honeypot:
  ip_source: remote_ip
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/8]
`, "honeypot.remote_ip_with_trusted_proxies"},
		{"sites.honeypot_kind", helpersStub + `
honeypot:
  sites: [main]
sites:
  - domains: example.com
    sitename: main
    honeypot: []
`, "sites.honeypot_kind"},
		{"sites.honeypot_unknown_key", helpersStub + `
honeypot:
  sites: [main]
sites:
  - domains: example.com
    sitename: main
    honeypot:
      foo: 1
`, "sites.honeypot_unknown_key"},
		{"sites.honeypot_ua_header_type", helpersStub + `
honeypot:
  sites: [main]
sites:
  - domains: example.com
    sitename: main
    honeypot:
      ua_header: [x]
`, "sites.honeypot_ua_header_type"},
		{"sites.honeypot_ua_header_empty", helpersStub + `
honeypot:
  sites: [main]
sites:
  - domains: example.com
    sitename: main
    honeypot:
      ua_header: "  "
`, "sites.honeypot_ua_header_empty"},
		{"sites.honeypot_ua_header_invalid", helpersStub + `
honeypot:
  sites: [main]
sites:
  - domains: example.com
    sitename: main
    honeypot:
      ua_header: "X Forwarded"
`, "sites.honeypot_ua_header_invalid"},
		{"sites.honeypot_not_participating", helpersStub + `
sites:
  - domains: example.com
    sitename: main
    honeypot:
      ua_header: X-Original-UA
`, "sites.honeypot_not_participating"},
		{"caddyfile.trusted_proxies_kind", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies: []
`, "caddyfile.trusted_proxies_kind"},
		{"caddyfile.trusted_proxies_unknown_key", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/8]
    nope: 1
`, "caddyfile.trusted_proxies_unknown_key"},
		{"caddyfile.trusted_proxies_ranges_type", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: 10.0.0.0/8
`, "caddyfile.trusted_proxies_ranges_type"},
		{"caddyfile.trusted_proxies_ranges_empty", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: []
`, "caddyfile.trusted_proxies_ranges_empty"},
		{"caddyfile.trusted_proxies_range_invalid", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/99]
`, "caddyfile.trusted_proxies_range_invalid"},
		{"caddyfile.trusted_proxies_range_catchall_v4", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [0.0.0.0/0]
`, "caddyfile.trusted_proxies_range_catchall"},
		{"caddyfile.trusted_proxies_range_catchall_v6", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: ["::/0"]
`, "caddyfile.trusted_proxies_range_catchall"},
		{"caddyfile.trusted_proxies_headers_type", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/8]
    headers: X-Forwarded-For
`, "caddyfile.trusted_proxies_headers_type"},
		{"caddyfile.trusted_proxies_header_invalid", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/8]
    headers: ["X Forwarded"]
`, "caddyfile.trusted_proxies_header_invalid"},
		{"caddyfile.trusted_proxies_strict_type", helpersStub + `
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/8]
    strict: [true]
`, "caddyfile.trusted_proxies_strict_type"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, issues := caddyconfig.DecodeAndValidate([]byte(tc.yaml))
			found := false
			for _, iss := range issues {
				if iss.Code == tc.code {
					found = true
					assert.Equal(t, caddyconfig.SeverityError, iss.Severity)
				}
			}
			assert.True(t, found, "expected %s, got %#v", tc.code, issues)
		})
	}
}

func TestDecodeAndValidate_trustedProxiesStrictDefaultAndFalse(t *testing.T) {
	omitted := []byte(helpersStub + `
honeypot:
  ip_source: client_ip
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/8]
`)
	doc, issues := caddyconfig.DecodeAndValidate(omitted)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Caddyfile)
	require.NotNil(t, doc.Caddyfile.TrustedProxies)
	assert.True(t, doc.Caddyfile.TrustedProxies.Strict)

	explicit := []byte(helpersStub + `
honeypot:
  ip_source: client_ip
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/8]
    strict: false
`)
	doc, issues = caddyconfig.DecodeAndValidate(explicit)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Caddyfile.TrustedProxies)
	assert.False(t, doc.Caddyfile.TrustedProxies.Strict)
}

func TestDecode_trustedProxiesBareAddrNormalized(t *testing.T) {
	data := []byte(helpersStub + `
honeypot:
  ip_source: client_ip
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.1, "2001:db8::1"]
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Caddyfile.TrustedProxies)
	assert.Equal(t, []string{"10.0.0.1/32", "2001:db8::1/128"}, doc.Caddyfile.TrustedProxies.Ranges)
}

func TestHoneypotConfig_Participates(t *testing.T) {
	none := caddyconfig.DefaultHoneypotConfig()
	assert.False(t, none.Participates("main"))

	listed := caddyconfig.HoneypotConfig{Sites: []string{"main", "shop"}}
	assert.True(t, listed.Participates("main"))
	assert.False(t, listed.Participates("other"))

	all := caddyconfig.HoneypotConfig{SitesAll: true}
	assert.True(t, all.Participates("main"))
	assert.True(t, all.Participates("uncategorized"))
}

func TestHoneypotConfig_TriggerMatches(t *testing.T) {
	h := caddyconfig.HoneypotConfig{TriggerPath: "/honeypot"}
	assert.True(t, h.TriggerMatches("/honeypot"))
	assert.True(t, h.TriggerMatches("/honeypot/"))
	assert.True(t, h.TriggerMatches("/honeypot/a?b=c"))
	assert.False(t, h.TriggerMatches("/honeypotx"))
}

func TestHoneypotConfig_UAHeaderFor(t *testing.T) {
	h := caddyconfig.HoneypotConfig{UAHeader: "X-Global-UA"}
	assert.Equal(t, "X-Global-UA", h.UAHeaderFor(nil))
	assert.Equal(t, "X-Global-UA", h.UAHeaderFor(&caddyconfig.SiteConfig{}))

	site := &caddyconfig.SiteConfig{Honeypot: &caddyconfig.SiteHoneypot{UAHeader: "X-Original-UA"}}
	assert.Equal(t, "X-Original-UA", h.UAHeaderFor(site))

	empty := caddyconfig.HoneypotConfig{}
	assert.Equal(t, "User-Agent", empty.UAHeaderFor(nil))
}

func TestDefaultTrustedProxyHeaders(t *testing.T) {
	assert.Equal(t, []string{
		"CloudFront-Viewer-Address",
		"X-Forwarded-For",
		"True-Client-IP",
		"CF-Connecting-IP",
	}, caddyconfig.DefaultTrustedProxyHeaders())
}

func TestDecode_sitesAllScalar(t *testing.T) {
	data := []byte(helpersStub + `
honeypot:
  sites: all
sites:
  - domains: example.com
    sitename: main
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Honeypot)
	assert.True(t, doc.Honeypot.SitesAll)
	assert.True(t, doc.Honeypot.Participates("main"))
}

func TestSchemaJSON_honeypotExampleAndRejectsUnknown(t *testing.T) {
	raw := caddyconfig.SchemaJSON()
	var schema map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &schema))

	props, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	honeypot, ok := props["honeypot"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, honeypot["additionalProperties"])

	caddyfile, ok := props["Caddyfile"].(map[string]any)
	require.True(t, ok)
	cfProps, ok := caddyfile["properties"].(map[string]any)
	require.True(t, ok)
	tp, ok := cfProps["trusted_proxies"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, tp["additionalProperties"])

	exampleYAML := []byte(`
honeypot:
  mode: observe
  trigger_path: /honeypot
  sites: [main, shop]
  ip_source: remote_ip
  ua_header: User-Agent
  retain_days: 30
sites:
  - domains: example.com
    sitename: main
    honeypot: { ua_header: X-Original-UA }
Caddyfile:
  trusted_proxies:
    ranges: [10.0.0.0/8]
    headers: [X-Forwarded-For]
    strict: true
`)
	var instance any
	require.NoError(t, yaml.Unmarshal(exampleYAML, &instance))
	assert.Empty(t, extraProperties(schema, instance, ""))

	var bad any
	require.NoError(t, yaml.Unmarshal([]byte("honeypot:\n  foo: 1\n"), &bad))
	extras := extraProperties(schema, bad, "")
	require.NotEmpty(t, extras)
	assert.Contains(t, extras, "honeypot.foo")
}

func TestExampleForPath_honeypotAndTrustedProxies(t *testing.T) {
	assert.NotEmpty(t, caddyconfig.ExampleForPath("honeypot.mode"))
	assert.NotEmpty(t, caddyconfig.ExampleForPath("Caddyfile.trusted_proxies.ranges"))
}

func extraProperties(schema map[string]any, instance any, path string) []string {
	addProps, addIsBool := schema["additionalProperties"].(bool)
	forbidExtra := addIsBool && !addProps
	props, _ := schema["properties"].(map[string]any)
	obj, ok := instance.(map[string]any)
	if !ok {
		return nil
	}
	var extras []string
	for k, v := range obj {
		childPath := k
		if path != "" {
			childPath = path + "." + k
		}
		sub, has := props[k]
		if !has {
			if forbidExtra {
				extras = append(extras, childPath)
			}
			continue
		}
		subMap, ok := sub.(map[string]any)
		if !ok {
			continue
		}
		extras = append(extras, extraProperties(subMap, v, childPath)...)
	}
	return extras
}

func TestDecodeAndValidate_honeypotHappyPathNoWarnings(t *testing.T) {
	data := []byte(helpersStub + `
honeypot:
  mode: block
  trigger_path: /honeypot
  sites: [main]
  ip_source: client_ip
  ua_header: User-Agent
  retain_days: 14
sites:
  - domains: example.com
    sitename: main
    honeypot:
      ua_header: X-Original-UA
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/8]
    headers: [X-Forwarded-For]
    strict: true
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Honeypot)
	assert.Equal(t, "block", doc.Honeypot.Mode)
	assert.Equal(t, []string{"main"}, doc.Honeypot.Sites)
	assert.True(t, doc.Honeypot.Participates("main"))
	assert.Equal(t, "X-Original-UA", doc.Honeypot.UAHeaderFor(&doc.Sites[0]))
	require.NotNil(t, doc.Caddyfile.TrustedProxies)
	assert.Equal(t, []string{"10.0.0.0/8"}, doc.Caddyfile.TrustedProxies.Ranges)
	for _, iss := range issues {
		assert.NotEqual(t, caddyconfig.SeverityWarning, iss.Severity)
	}
}
