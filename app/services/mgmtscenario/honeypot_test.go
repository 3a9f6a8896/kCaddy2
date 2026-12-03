package mgmtscenario_test

import (
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtscenario"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateSection_GlobalSettingsAppliesHoneypot(t *testing.T) {
	t.Parallel()
	raw := []byte(`
helpers:
  headers: {}
  filters: {}
sites:
  - domains: example.com
    sitename: main
`)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
	}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.GlobalSettings, map[string]any{
		"honeypot": map[string]any{
			"mode":         "block",
			"trigger_path": "/hp",
			"sites":        []any{"main"},
			"ip_source":    "remote_ip",
			"ua_header":    "X-Bot-UA",
			"retain_days":  7,
		},
	})
	require.NoError(t, err)
	require.NotNil(t, got.Clone)
	require.NotNil(t, got.Clone.Honeypot)
	assert.Equal(t, "block", got.Clone.Honeypot.Mode)
	assert.Equal(t, "/hp", got.Clone.Honeypot.TriggerPath)
	assert.Equal(t, []string{"main"}, got.Clone.Honeypot.Sites)
	assert.Equal(t, "remote_ip", got.Clone.Honeypot.IPSource)
	assert.Equal(t, "X-Bot-UA", got.Clone.Honeypot.UAHeader)
	assert.Equal(t, 7, got.Clone.Honeypot.RetainDays)
}

func TestValidateSection_MainSiteAppliesTrustedProxies(t *testing.T) {
	t.Parallel()
	raw := []byte(`
helpers:
  headers: {}
  filters: {}
honeypot:
  ip_source: client_ip
Caddyfile:
  import_folders: [sites-enabled]
`)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
	}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.MainSite, map[string]any{
		"Caddyfile": map[string]any{
			"trusted_proxies": map[string]any{
				"ranges":  []any{"10.0.0.0/8"},
				"headers": []any{"X-Forwarded-For"},
				"strict":  true,
			},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, got.Clone)
	require.NotNil(t, got.Clone.Caddyfile)
	require.NotNil(t, got.Clone.Caddyfile.TrustedProxies)
	assert.Equal(t, []string{"10.0.0.0/8"}, got.Clone.Caddyfile.TrustedProxies.Ranges)
	assert.Equal(t, []string{"X-Forwarded-For"}, got.Clone.Caddyfile.TrustedProxies.Headers)
	assert.True(t, got.Clone.Caddyfile.TrustedProxies.Strict)
}

func TestValidateSection_SiteAppliesHoneypotUAHeader(t *testing.T) {
	t.Parallel()
	raw := []byte(`
helpers:
  headers: {}
  filters: {}
honeypot:
  sites: [main]
sites:
  - domains: example.com
    sitename: main
`)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
	}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.Site, map[string]any{
		"main": map[string]any{
			"honeypot": map[string]any{
				"ua_header": "X-Original-UA",
			},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, got.Clone)
	require.Len(t, got.Clone.Sites, 1)
	require.NotNil(t, got.Clone.Sites[0].Honeypot)
	assert.Equal(t, "X-Original-UA", got.Clone.Sites[0].Honeypot.UAHeader)
}

func TestValidateSection_HoneypotRejectsInvalidModeAndRetainDays(t *testing.T) {
	t.Parallel()
	raw := []byte(`
helpers:
  headers: {}
  filters: {}
sites:
  - domains: example.com
    sitename: main
`)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
	}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.GlobalSettings, map[string]any{
		"honeypot": map[string]any{
			"mode":        "banana",
			"retain_days": -5,
		},
	})
	require.NoError(t, err)
	assert.True(t, hasCode(got.Issues, "honeypot.mode_value"))
	assert.True(t, hasCode(got.Issues, "honeypot.retain_days_range"))
}

func TestValidateSection_HoneypotOnMainSiteOutOfScope(t *testing.T) {
	t.Parallel()
	raw := []byte(`
helpers:
  headers: {}
  filters: {}
Caddyfile:
  import_folders: [sites-enabled]
`)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
	}})
	got, err := svc.ValidateSection(t.Context(), liveID(), api.MainSite, map[string]any{
		"honeypot": map[string]any{"mode": "block"},
	})
	require.NoError(t, err)
	assert.True(t, hasCode(got.Issues, "scope.out_of_scope"))
	require.NotNil(t, got.Clone)
	if got.Clone.Honeypot != nil {
		assert.NotEqual(t, "block", got.Clone.Honeypot.Mode)
	}
}

func TestGet_ProjectsHoneypotAndTrustedProxies(t *testing.T) {
	t.Parallel()
	raw := []byte(`
helpers:
  headers: {}
  filters: {}
honeypot:
  mode: observe
  trigger_path: /honeypot
  sites: [main]
  ip_source: client_ip
  ua_header: User-Agent
  retain_days: 30
Caddyfile:
  import_folders: [sites-enabled]
  trusted_proxies:
    ranges: [10.0.0.0/8]
    headers: [X-Forwarded-For]
    strict: true
sites:
  - domains: example.com
    sitename: main
    honeypot:
      ua_header: X-Original-UA
`)
	svc := mgmtscenario.New(stubConfig{doc: api.KcaddyConfigDocument{
		Exists:  exists(true),
		Content: string(raw),
	}})
	detail, err := svc.Get(t.Context(), liveID())
	require.NoError(t, err)
	require.Len(t, detail.Components.GlobalSettings, 1)
	gs := detail.Components.GlobalSettings[0].Payload
	require.Contains(t, gs, "honeypot")
	hp, ok := gs["honeypot"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "observe", hp["mode"])
	assert.Equal(t, "/honeypot", hp["trigger_path"])

	require.Len(t, detail.Components.MainSite, 1)
	ms := detail.Components.MainSite[0].Payload
	require.Contains(t, ms, "trusted_proxies")
	tp, ok := ms["trusted_proxies"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, tp, "ranges")

	require.Len(t, detail.Components.Site, 1)
	siteHP, ok := detail.Components.Site[0].Payload["honeypot"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "X-Original-UA", siteHP["ua_header"])
}
