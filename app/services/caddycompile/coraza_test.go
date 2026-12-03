package caddycompile_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuild_corazaInjectOrderAndPaths(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy:
    app:
      uri: http://127.0.0.1:8080
      matcher: "*"
Caddyfile:
  import_folders: ["sites-enabled"]
  http:
    http: true
    https: true
    http_port: 80
    https_port: 443
  headers_template: default
sites:
  - domains: a.example.com
    sitename: site-alpha
    group: shared-group
    headers_template: default
    reverse_proxy_template: app
  - domains: b.example.com
    sitename: site-beta
    group: shared-group
    headers_template: default
    reverse_proxy_template: app
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     logDir,
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid, "issues: %#v", res.Issues)
	require.True(t, res.Built)

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	ms := string(main)

	require.Contains(t, ms, "order ja4 first")
	require.Contains(t, ms, "order coraza_waf after ja4")
	require.NotContains(t, ms, "order coraza_waf first")
	require.Contains(t, ms, "listener_wrappers")
	// ja4 before tls in listener_wrappers
	lw := ms[strings.Index(ms, "listener_wrappers"):]
	ja4Idx := strings.Index(lw, "ja4")
	tlsIdx := strings.Index(lw, "tls")
	require.GreaterOrEqual(t, ja4Idx, 0)
	require.GreaterOrEqual(t, tlsIdx, 0)
	require.Less(t, ja4Idx, tlsIdx, "ja4 must appear before tls in listener_wrappers")

	uncat := filepath.Join(logDir, "global-logger", "uncategorized.jsonl")
	require.Contains(t, ms, "SecAuditLog "+uncat)
	require.Contains(t, ms, "SecRuleEngine DetectionOnly")

	// Grouped sites share one .caddy file named after the group, but audit paths use sitenames.
	groupFile := filepath.Join(out, "sites-enabled", "shared-group.caddy")
	siteBytes, err := os.ReadFile(groupFile)
	require.NoError(t, err)
	ss := string(siteBytes)

	alphaPath := filepath.Join(logDir, "global-logger", "site-alpha.jsonl")
	betaPath := filepath.Join(logDir, "global-logger", "site-beta.jsonl")
	require.Contains(t, ss, "SecAuditLog "+alphaPath)
	require.Contains(t, ss, "SecAuditLog "+betaPath)
	require.NotEqual(t, alphaPath, betaPath)
	require.NotContains(t, ss, "SecAuditLog "+filepath.Join(logDir, "global-logger", "shared-group.jsonl"))

	// Site directive order: ja4 then coraza_waf (first occurrence pair).
	assertJA4BeforeCoraza(t, ss)
	assertInjectRouteOrder(t, ss)
	assertInjectRouteOrder(t, ms)

	glDir := caddycompile.GlobalLoggerDir(logDir)
	st, err := os.Stat(glDir)
	require.NoError(t, err)
	require.True(t, st.IsDir())
	require.Equal(t, os.FileMode(0o750), st.Mode().Perm())
}

func TestBuild_corazaCRSEnabledIncludes(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
coraza:
  crs_enabled: true
  request_body_access: true
  audit_log_parts: "ABFHZ"
  rotation:
    dir_mode: "0700"
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy: {}
Caddyfile:
  import_folders: ["sites-enabled"]
sites:
  - domains: crs.example.com
    sitename: crs-site
    headers_template: default
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     logDir,
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Built)

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "crs-site.caddy"))
	require.NoError(t, err)
	ss := string(site)
	require.Contains(t, ss, "load_owasp_crs")
	require.Contains(t, ss, "Include @owasp_crs/*.conf")
	require.Contains(t, ss, "SecRequestBodyAccess On")
	require.Contains(t, ss, "SecAuditLogParts ABFHZ")
	require.Contains(t, ss, "SecRuleEngine DetectionOnly")
	require.NotContains(t, ss, "@unconditionalMatch")

	st, err := os.Stat(caddycompile.GlobalLoggerDir(logDir))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), st.Mode().Perm())
}

func TestBuild_customCaddyfileWarnsNoInject(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	customBody := "# operator owned\n:8080 {\n\trespond \"custom\" 200\n}\n"
	customPath := filepath.Join(root, "custom.caddy")
	require.NoError(t, os.WriteFile(customPath, []byte(customBody), 0o644))

	body := `
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy: {}
Caddyfile:
  custom_caddyfile: custom.caddy
sites:
  - domains: custom.example.com
    sitename: still-generated
    headers_template: default
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     filepath.Join(root, "logs"),
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid)
	require.True(t, res.Built)

	var found bool
	for _, iss := range res.Issues {
		if iss.Code == "custom_caddyfile_no_coraza_inject" {
			found = true
			assert.Equal(t, "warning", string(iss.Severity))
		}
	}
	require.True(t, found, "expected warning custom_caddyfile_no_coraza_inject, got %#v", res.Issues)

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	require.Equal(t, customBody, string(main))
	require.NotContains(t, string(main), "coraza_waf")
	require.NotContains(t, string(main), "order coraza_waf first")
	require.NotContains(t, string(main), "order ja4 first")
	require.NotContains(t, string(main), "order coraza_waf after ja4")
}

func assertJA4BeforeCoraza(t *testing.T, body string) {
	t.Helper()
	ja4 := strings.Index(body, "ja4 {")
	coraza := strings.Index(body, "coraza_waf {")
	require.GreaterOrEqual(t, ja4, 0, "missing ja4 handler")
	require.GreaterOrEqual(t, coraza, 0, "missing coraza_waf")
	require.Less(t, ja4, coraza, "ja4 must appear before coraza_waf in site block")
}

func assertInjectRouteOrder(t *testing.T, body string) {
	t.Helper()
	routeIdx := strings.Index(body, "route {")
	require.GreaterOrEqual(t, routeIdx, 0, "missing route wrap")
	segment := body[routeIdx:]
	end := strings.Index(segment, "\n\t}")
	if end < 0 {
		end = len(segment)
	}
	routeBody := segment[:end]

	ja4 := strings.Index(routeBody, "ja4 {")
	stripJa4 := strings.Index(routeBody, "request_header -Ja4")
	stripOverridden := strings.Index(routeBody, "request_header -X-KCaddy-Ja4-Overridden")
	stripOverrideHdr := strings.Index(routeBody, "request_header -X-KCaddy-Ja4-Override-Header")
	setJa4 := strings.Index(routeBody, "request_header Ja4 {http.vars.ja4}")
	coraza := strings.Index(routeBody, "coraza_waf {")

	require.GreaterOrEqual(t, ja4, 0, "missing ja4 inside route")
	require.GreaterOrEqual(t, stripJa4, 0, "missing request_header -Ja4")
	require.GreaterOrEqual(t, stripOverridden, 0, "missing strip X-KCaddy-Ja4-Overridden")
	require.GreaterOrEqual(t, stripOverrideHdr, 0, "missing strip X-KCaddy-Ja4-Override-Header")
	require.GreaterOrEqual(t, setJa4, 0, "missing request_header Ja4 set")
	require.GreaterOrEqual(t, coraza, 0, "missing coraza_waf inside route")

	require.Less(t, ja4, stripJa4, "ja4 before anti-spoof strips")
	require.Less(t, stripJa4, stripOverridden)
	require.Less(t, stripOverridden, stripOverrideHdr)
	require.Less(t, stripOverrideHdr, setJa4, "strips before Ja4 set")
	require.Less(t, setJa4, coraza, "Ja4 set before coraza_waf")

	// Never emit response-header strip for request spoof mitigation (R10).
	require.NotContains(t, routeBody, "\theader {")
	require.NotContains(t, routeBody, "\theader -Ja4")
	require.NotContains(t, routeBody, "\theader -X-KCaddy")
}

func TestBuild_ja4hEnabled_globalOrderAndDirective(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
fingerprints:
  ja4h: true
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy:
    app:
      uri: http://127.0.0.1:8080
      matcher: "*"
Caddyfile:
  import_folders: ["sites-enabled"]
  http:
    http: true
    http_port: 80
  headers_template: default
sites:
  - domains: ja4h.example.com
    sitename: ja4h-site
    headers_template: default
    reverse_proxy_template: app
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     logDir,
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Built)

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	ms := string(main)
	require.Contains(t, ms, "order ja4 first")
	require.Contains(t, ms, "order ja4h_header after ja4")
	require.Contains(t, ms, "order coraza_waf after ja4h_header")
	require.NotContains(t, ms, "order coraza_waf after ja4\n")
	require.NotContains(t, ms, "order request_header")

	// Global order relative positions
	ja4Order := strings.Index(ms, "order ja4 first")
	ja4hOrder := strings.Index(ms, "order ja4h_header after ja4")
	corazaOrder := strings.Index(ms, "order coraza_waf after ja4h_header")
	require.Less(t, ja4Order, ja4hOrder)
	require.Less(t, ja4hOrder, corazaOrder)

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "ja4h-site.caddy"))
	require.NoError(t, err)
	ss := string(site)
	assertInjectRouteOrder(t, ss)
	require.Contains(t, ss, "ja4h_header")
	ja4hIdx := strings.Index(ss, "ja4h_header")
	corazaIdx := strings.Index(ss, "coraza_waf {")
	setJa4Idx := strings.Index(ss, "request_header Ja4 {http.vars.ja4}")
	require.Less(t, setJa4Idx, ja4hIdx, "ja4h_header after Ja4 set")
	require.Less(t, ja4hIdx, corazaIdx, "ja4h_header before coraza_waf")
}

func TestBuild_ja4UpstreamOverride_mapDefaultEmpty(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy:
    app:
      uri: http://127.0.0.1:8080
      matcher: "*"
Caddyfile:
  import_folders: ["sites-enabled"]
  headers_template: default
sites:
  - domains: cdn.example.com
    sitename: cdn-site
    headers_template: default
    reverse_proxy_template: app
    ja4_upstream_header: CloudFront-Viewer-JA4-Fingerprint
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     logDir,
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Built, "issues: %#v", res.Issues)

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "cdn-site.caddy"))
	require.NoError(t, err)
	ss := string(site)
	assertInjectRouteOrder(t, ss)

	require.Contains(t, ss, `map {http.request.header.CloudFront-Viewer-JA4-Fingerprint} {http.vars.ja4} {`)
	require.Contains(t, ss, `default ""`)
	require.Contains(t, ss, `~^\s*$ ""`)
	require.Contains(t, ss, `~^(.+)$ "${1}"`)
	require.Contains(t, ss, `request_header X-KCaddy-Ja4-Overridden "true"`)
	require.Contains(t, ss, `request_header X-KCaddy-Ja4-Override-Header "CloudFront-Viewer-JA4-Fingerprint"`)

	// map before Ja4 set; provenance after Ja4 set; before coraza
	mapIdx := strings.Index(ss, "map {http.request.header.CloudFront-Viewer-JA4-Fingerprint}")
	setJa4 := strings.Index(ss, "request_header Ja4 {http.vars.ja4}")
	prov := strings.Index(ss, `request_header X-KCaddy-Ja4-Overridden "true"`)
	coraza := strings.Index(ss, "coraza_waf {")
	require.Less(t, mapIdx, setJa4)
	require.Less(t, setJa4, prov)
	require.Less(t, prov, coraza)

	// Catch-all (no site override) must still strip + set local Ja4, no map/provenance.
	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	ms := string(main)
	assertInjectRouteOrder(t, ms)
	require.NotContains(t, ms, "map {http.request.header.")
	require.NotContains(t, ms, `X-KCaddy-Ja4-Overridden "true"`)
	require.NotContains(t, ms, "order request_header")
}

func TestBuild_ja4hFalse_noJa4hOrderOrDirective(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	body := `
fingerprints:
  ja4h: false
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy: {}
Caddyfile:
  import_folders: ["sites-enabled"]
  headers_template: default
sites:
  - domains: noja4h.example.com
    sitename: noja4h
    headers_template: default
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     filepath.Join(root, "logs"),
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Built)

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	ms := string(main)
	require.Contains(t, ms, "order ja4 first")
	require.Contains(t, ms, "order coraza_waf after ja4")
	require.NotContains(t, ms, "ja4h_header")
	require.NotContains(t, ms, "order request_header")

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "noja4h.caddy"))
	require.NoError(t, err)
	ss := string(site)
	assertInjectRouteOrder(t, ss)
	require.NotContains(t, ss, "ja4h_header")
}

func TestBuild_goldenCorazaJA4Ordering(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy:
    app:
      uri: http://127.0.0.1:8080
      matcher: "*"
Caddyfile:
  import_folders: ["sites-enabled"]
  http:
    http: true
    http_port: 80
  headers_template: default
  respond:
    body: OK
    code: 200
sites:
  - domains: golden.example.com
    sitename: golden
    headers_template: default
    reverse_proxy_template: app
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     logDir,
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Built)

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "golden.caddy"))
	require.NoError(t, err)

	goldenMain := filepath.Join("testdata", "golden", "coraza_main.caddy")
	goldenSite := filepath.Join("testdata", "golden", "coraza_site.caddy")
	wantMain, err := os.ReadFile(goldenMain)
	require.NoError(t, err)
	wantSite, err := os.ReadFile(goldenSite)
	require.NoError(t, err)

	// Normalize log dir absolute paths in golden via placeholder.
	wantMainS := strings.ReplaceAll(string(wantMain), "{{LOG_DIR}}", logDir)
	wantSiteS := strings.ReplaceAll(string(wantSite), "{{LOG_DIR}}", logDir)

	assert.Equal(t, strings.TrimSpace(wantMainS), strings.TrimSpace(string(main)))
	assert.Equal(t, strings.TrimSpace(wantSiteS), strings.TrimSpace(string(site)))
	assertInjectRouteOrder(t, string(main))
	assertInjectRouteOrder(t, string(site))
}

// Caddyfile without http: must still emit :80 catch-all → uncategorized.jsonl
// so Hosts outside sites: (e.g. 127.0.0.1) are audited.
func TestBuild_caddyfileOmitsHTTP_stillEmitsUncategorizedCatchAll(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy:
    app:
      uri: http://127.0.0.1:8080
      matcher: "*"
Caddyfile:
  import_folders: ["sites-enabled"]
  headers_template: default
sites:
  - domains: example.localhost
    sitename: main
    headers_template: default
    reverse_proxy_template: app
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     logDir,
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid, "issues: %#v", res.Issues)
	require.True(t, res.Built)

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	ms := string(main)

	require.Contains(t, ms, ":80 {", "wildcard catch-all must default on when Caddyfile.http omitted")
	uncat := filepath.Join(logDir, "global-logger", "uncategorized.jsonl")
	require.Contains(t, ms, "SecAuditLog "+uncat)
	assertJA4BeforeCoraza(t, ms)
	assertInjectRouteOrder(t, ms)
}

func TestBuild_omittedCaddyfileKey_stillEmitsUncategorizedCatchAll(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy: {}
sites:
  - domains: example.localhost
    sitename: main
    headers_template: default
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     logDir,
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid, "issues: %#v", res.Issues)

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	ms := string(main)
	require.Contains(t, ms, ":80 {")
	require.Contains(t, ms, "SecAuditLog "+filepath.Join(logDir, "global-logger", "uncategorized.jsonl"))
}

func TestBuild_handleSitesKeepHandlesInsideCorazaRoute(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers: {}
  reverse_proxy:
    echo_handles:
      uri: http://echo:8080
      matcher: "*"
Caddyfile:
  import_folders: ["sites-enabled"]
  headers_template: default
sites:
  - domains: handles-05.edge.localhost
    sitename: ehandles_05
    headers_template: default
    handle:
      - matcher: "/special*"
        respond:
          code: 200
          body: handle-hit
      - matcher: "*"
        reverse_proxy_template: echo_handles
`
	cfg := writeConfig(t, root, body)
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     logDir,
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid, "issues: %#v", res.Issues)
	require.True(t, res.Built)

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "ehandles_05.caddy"))
	require.NoError(t, err)
	ms := string(site)

	corazaIdx := strings.Index(ms, "coraza_waf")
	handleIdx := strings.Index(ms, "handle /special*")
	closeIdx := strings.LastIndex(ms, "\n\t}")
	require.Greater(t, corazaIdx, 0)
	require.Greater(t, handleIdx, corazaIdx, "handle blocks must follow coraza inside the same route")
	require.Greater(t, closeIdx, handleIdx, "route must close after handle blocks")
	require.NotContains(t, ms, "\n\t}\n\n\timport ../helpers/headers/default.caddy\n\n\thandle", "handle blocks must not sit outside coraza route")
}
