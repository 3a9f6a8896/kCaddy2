package caddyconfig_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeAndValidate_validMinimal(t *testing.T) {
	data := readTestdata(t, "valid_minimal.yaml")
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc)
	assert.Equal(t, "/etc/caddy", doc.Paths.Root)
	assert.Contains(t, doc.Headers, "default")
	assert.Contains(t, doc.Filters, "block_bots")
}

func TestDecodeAndValidate_unknownPathsKey(t *testing.T) {
	data := []byte("paths:\n  root: /etc/caddy\n  nope: x\nhelpers:\n  headers: {}\n  filters: {}\n")
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.NotEmpty(t, issues)
	assert.Equal(t, "paths.nope", issues[0].Path)
	assert.Equal(t, "paths.unknown_key", issues[0].Code)
	assert.Greater(t, issues[0].Line, 0)
}

func TestDecodeAndValidate_badHeaderSet(t *testing.T) {
	data := []byte(`
helpers:
  headers:
    bad:
      set: ["NoColon"]
  filters: {}
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.NotEmpty(t, issues)
	found := false
	for _, iss := range issues {
		if iss.Code == "headers.set_kv" {
			found = true
			assert.Contains(t, iss.Path, "set[0]")
			assert.NotEmpty(t, iss.Example)
		}
	}
	assert.True(t, found, "expected headers.set_kv issue, got %#v", issues)
}

func TestDecodeAndValidate_badFilter(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters:
    x:
      type: wrong
      kind: ip
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.GreaterOrEqual(t, len(issues), 2) // type + list_required
	codes := map[string]bool{}
	for _, iss := range issues {
		codes[iss.Code] = true
	}
	assert.True(t, codes["filters.type"])
	assert.True(t, codes["filters.list_required"])
}

func TestDecodeAndValidate_accumulatesAll(t *testing.T) {
	data := []byte(`
paths:
  root: relative
  www: a/b
helpers:
  headers:
    h:
      set: ["bad"]
  filters:
    f:
      type: blacklist
      kind: ua
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.GreaterOrEqual(t, len(issues), 3)
}

func TestDecodeAndValidate_matchersAndReverseProxy(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
  matchers:
    ok:
      - host: example.com
    bad-name:
      - path: /x
    empty: []
    badclause:
      - nope: 1
    glob_bad:
      name: fine
      clauses:
        - status: "4xx"
  reverse_proxy:
    up:
      uri: http://127.0.0.1:8080
      matchers_templates: "../evil"
      header_up:
        set: ["X-Real-IP: {http.request.header.X-Forwarded-For}"]
      transport:
        mode: http
      handle_response:
        matcher: "@err"
        error:
          status: 502
          message: upstream
    missing_uri: {}
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.NotNil(t, doc)
	codes := map[string]bool{}
	for _, iss := range issues {
		codes[iss.Code] = true
	}
	assert.True(t, codes["matcher.profile_name"], "bad-name profile key: %#v", issues)
	assert.True(t, codes["matcher.empty"], "empty matcher: %#v", issues)
	assert.True(t, codes["matcher.unknown_clause"], "unknown clause: %#v", issues)
	assert.True(t, codes["matchers.templates_glob"], "glob path: %#v", issues)
	assert.True(t, codes["rpx.uri"], "missing uri: %#v", issues)
	assert.Contains(t, doc.Matchers, "ok")
	assert.Contains(t, doc.ReverseProxies, "up")
	assert.Equal(t, "http://127.0.0.1:8080", doc.ReverseProxies["up"].URI)
}

func TestDecodeAndValidate_helpersUnknownKey(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
  weird: {}
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.NotEmpty(t, issues)
	assert.Equal(t, "helpers.unknown_key", issues[0].Code)
}

func TestDecodeAndValidate_fullSchemaAllowlistAndSites(t *testing.T) {
	data := []byte(`
force_rebuild: false
paths:
  root: /etc/caddy
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers:
    hostex:
      - host: example.com
  reverse_proxy:
    app:
      uri: http://127.0.0.1:8080
Caddyfile:
  import_folders: ["sites-enabled"]
  matchers_templates: ["hostex"]
  reverse_proxy_template: app
sites:
  - domains: example.com
    sitename: main
    matchers_templates: ["missing"]
    reverse_proxy_template: nope
    handle:
      - mode: none
        headers_template: default
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	codes := map[string]bool{}
	for _, iss := range issues {
		codes[iss.Code] = true
	}
	assert.True(t, codes["xref.matcher"], "%#v", issues)
	assert.True(t, codes["xref.rpx"], "%#v", issues)
}

func TestDecodeAndValidate_unknownRootKey(t *testing.T) {
	data := []byte("nope: 1\nhelpers:\n  headers: {}\n  filters: {}\n")
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.NotEmpty(t, issues)
	assert.Equal(t, "root.unknown_key", issues[0].Code)
}

func TestDecodeAndValidate_importFoldersDotDot(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
Caddyfile:
  import_folders: ["../evil"]
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	codes := map[string]bool{}
	for _, iss := range issues {
		codes[iss.Code] = true
	}
	assert.True(t, codes["caddyfile.import_dotdot"], "%#v", issues)
}

func TestDecodeAndValidate_corazaHappyPath(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
coraza:
  crs_enabled: true
  request_body_access: true
  audit_log_parts: "ABFHZ"
  audit_log_relevant_status: "403"
  crs_version_pin: "4.14.0"
  rotation:
    max_size_mb: 50
    keep: 3
    retain_days: 30
    dir_mode: "0700"
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Coraza)
	assert.True(t, doc.Coraza.CRSEnabled)
	assert.True(t, doc.Coraza.RequestBodyAccess)
	assert.Equal(t, "ABFHZ", doc.Coraza.AuditLogParts)
	assert.Equal(t, "403", doc.Coraza.AuditLogRelevantStatus)
	assert.Equal(t, "4.14.0", doc.Coraza.CRSVersionPin)
	assert.Equal(t, 50, doc.Coraza.Rotation.MaxSizeMB)
	assert.Equal(t, 3, doc.Coraza.Rotation.Keep)
	assert.Equal(t, 30, doc.Coraza.Rotation.RetainDays)
	assert.Equal(t, "0700", doc.Coraza.Rotation.DirMode)
}

func TestDecodeAndValidate_corazaDefaultsWhenOmitted(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Coraza)
	assert.False(t, doc.Coraza.CRSEnabled)
	assert.False(t, doc.Coraza.RequestBodyAccess)
	assert.Equal(t, caddyconfig.DefaultCorazaAuditLogParts, doc.Coraza.AuditLogParts)
	assert.Equal(t, caddyconfig.DefaultCorazaMaxSizeMB, doc.Coraza.Rotation.MaxSizeMB)
	assert.Equal(t, caddyconfig.DefaultCorazaKeep, doc.Coraza.Rotation.Keep)
	assert.Equal(t, caddyconfig.DefaultCorazaRetainDays, doc.Coraza.Rotation.RetainDays)
	assert.Equal(t, caddyconfig.DefaultCorazaDirMode, doc.Coraza.Rotation.DirMode)
}

func TestDecodeAndValidate_corazaPartialDefaults(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
coraza:
  crs_enabled: true
  rotation:
    retain_days: 21
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Coraza)
	assert.True(t, doc.Coraza.CRSEnabled)
	assert.False(t, doc.Coraza.RequestBodyAccess)
	assert.Equal(t, caddyconfig.DefaultCorazaAuditLogParts, doc.Coraza.AuditLogParts)
	assert.Equal(t, caddyconfig.DefaultCorazaMaxSizeMB, doc.Coraza.Rotation.MaxSizeMB)
	assert.Equal(t, caddyconfig.DefaultCorazaKeep, doc.Coraza.Rotation.Keep)
	assert.Equal(t, 21, doc.Coraza.Rotation.RetainDays)
	assert.Equal(t, caddyconfig.DefaultCorazaDirMode, doc.Coraza.Rotation.DirMode)
}

func TestDecodeAndValidate_corazaUnknownKey(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
coraza:
  weird: true
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.NotEmpty(t, issues)
	found := false
	for _, iss := range issues {
		if iss.Code == "coraza.unknown_key" {
			found = true
			assert.Equal(t, "coraza.weird", iss.Path)
		}
	}
	assert.True(t, found, "expected coraza.unknown_key, got %#v", issues)
}

func TestDecodeAndValidate_corazaForbiddenOffKeys(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
coraza:
  enabled: false
  off: true
  engine: DetectionOnly
  SecRuleEngine: Off
  crs_enabled: true
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.NotNil(t, doc)
	codes := map[string]int{}
	for _, iss := range issues {
		codes[iss.Code]++
	}
	assert.Equal(t, 4, codes["coraza.forbidden_key"], "%#v", issues)
	assert.True(t, doc.Coraza.CRSEnabled)
	// Unknown+forbidden accumulate; no fail-fast.
	assert.GreaterOrEqual(t, len(issues), 4)
}

func TestSchemaJSON_includesCoraza(t *testing.T) {
	s := caddyconfig.SchemaJSON()
	assert.Contains(t, s, `"coraza"`)
	assert.Contains(t, s, `"crs_enabled"`)
	assert.Contains(t, s, `"audit_log_parts"`)
	assert.Contains(t, s, `"dir_mode"`)
	assert.Contains(t, s, `"audit_log_relevant_status"`)
	assert.Contains(t, s, `"crs_version_pin"`)
}

func TestDecodeAndValidate_fingerprintsDefaultsWhenOmitted(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Fingerprints)
	assert.False(t, doc.Fingerprints.JA4H)
}

func TestDecodeAndValidate_fingerprintsJA4HOmittedDefaultsFalse(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
fingerprints: {}
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Fingerprints)
	assert.False(t, doc.Fingerprints.JA4H)
}

func TestDecodeAndValidate_fingerprintsJA4HTrue(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
fingerprints:
  ja4h: true
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.NotNil(t, doc.Fingerprints)
	assert.True(t, doc.Fingerprints.JA4H)
}

func TestDecodeAndValidate_fingerprintsUnknownKey(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
fingerprints:
  ja: true
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.NotEmpty(t, issues)
	found := false
	for _, iss := range issues {
		if iss.Code == "fingerprints.unknown_key" {
			found = true
			assert.Equal(t, "fingerprints.ja", iss.Path)
		}
	}
	assert.True(t, found, "expected fingerprints.unknown_key, got %#v", issues)
}

func TestDecodeAndValidate_fingerprintsJA4HType(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
fingerprints:
  ja4h: "yes-please"
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.NotEmpty(t, issues)
	found := false
	for _, iss := range issues {
		if iss.Code == "fingerprints.ja4h_type" {
			found = true
			assert.Equal(t, "fingerprints.ja4h", iss.Path)
		}
	}
	assert.True(t, found, "expected fingerprints.ja4h_type, got %#v", issues)
}

func TestDecodeAndValidate_ja4UpstreamHeaderHappyPath(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
sites:
  - domains: app.example.com
    sitename: app
    ja4_upstream_header: CloudFront-Viewer-JA4-Fingerprint
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.Len(t, doc.Sites, 1)
	assert.Equal(t, "CloudFront-Viewer-JA4-Fingerprint", doc.Sites[0].JA4UpstreamHeader)
}

func TestDecodeAndValidate_ja4UpstreamHeaderOmittedUnset(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
sites:
  - domains: app.example.com
    sitename: app
`)
	doc, issues := caddyconfig.DecodeAndValidate(data)
	require.Empty(t, issues, "%v", issues)
	require.Len(t, doc.Sites, 1)
	assert.Equal(t, "", doc.Sites[0].JA4UpstreamHeader)
}

func TestDecodeAndValidate_ja4UpstreamHeaderEmpty(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
sites:
  - domains: app.example.com
    sitename: app
    ja4_upstream_header: "   "
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.NotEmpty(t, issues)
	found := false
	for _, iss := range issues {
		if iss.Code == "sites.ja4_upstream_header_empty" {
			found = true
			assert.Equal(t, "sites[0].ja4_upstream_header", iss.Path)
		}
	}
	assert.True(t, found, "expected sites.ja4_upstream_header_empty, got %#v", issues)
}

func TestDecodeAndValidate_ja4UpstreamHeaderInvalid(t *testing.T) {
	data := []byte(`
helpers:
  headers: {}
  filters: {}
sites:
  - domains: app.example.com
    sitename: app
    ja4_upstream_header: "Bad Header/Name"
`)
	_, issues := caddyconfig.DecodeAndValidate(data)
	require.NotEmpty(t, issues)
	found := false
	for _, iss := range issues {
		if iss.Code == "sites.ja4_upstream_header_invalid" {
			found = true
			assert.Equal(t, "sites[0].ja4_upstream_header", iss.Path)
		}
	}
	assert.True(t, found, "expected sites.ja4_upstream_header_invalid, got %#v", issues)
}

func TestDecodeAndValidate_ja4UpstreamHeaderReserved(t *testing.T) {
	cases := []struct {
		name  string
		value string
	}{
		{"Ja4", "Ja4"},
		{"JA4", "JA4"},
		{"Ja4h", "Ja4h"},
		{"JA4H", "JA4H"},
		{"X-KCaddy-Ja4-Overridden", "X-KCaddy-Ja4-Overridden"},
		{"X-KCaddy-Ja4-Override-Header", "X-KCaddy-Ja4-Override-Header"},
		{"x-kcaddy-ja4-overridden", "x-kcaddy-ja4-overridden"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(fmt.Sprintf(`
helpers:
  headers: {}
  filters: {}
sites:
  - domains: app.example.com
    sitename: app
    ja4_upstream_header: %q
`, tc.value))
			_, issues := caddyconfig.DecodeAndValidate(data)
			require.NotEmpty(t, issues)
			found := false
			for _, iss := range issues {
				if iss.Code == "sites.ja4_upstream_header_reserved" {
					found = true
					assert.Equal(t, "sites[0].ja4_upstream_header", iss.Path)
				}
			}
			assert.True(t, found, "expected sites.ja4_upstream_header_reserved for %q, got %#v", tc.value, issues)
		})
	}
}

func TestSchemaJSON_includesFingerprintsAndJA4Upstream(t *testing.T) {
	s := caddyconfig.SchemaJSON()
	assert.Contains(t, s, `"fingerprints"`)
	assert.Contains(t, s, `"ja4h"`)
	assert.Contains(t, s, `"ja4_upstream_header"`)
}

func TestFormatText_summarizesAfterSix(t *testing.T) {
	var issues []caddyconfig.Issue
	for i := 0; i < 8; i++ {
		issues = append(issues, caddyconfig.Issue{
			Path: "p", Message: "m", Code: "c", Severity: caddyconfig.SeverityError,
		})
	}
	text := caddyconfig.FormatText(issues)
	assert.Contains(t, text, "total issues: 8")
	assert.Contains(t, text, "and 2 more")
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return b
}
