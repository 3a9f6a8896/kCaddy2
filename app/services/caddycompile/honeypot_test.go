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

func TestBuild_goldenHoneypotSiteBlock(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
honeypot:
  mode: block
  sites: [golden]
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
		AssetsDir:  filepath.Join(out, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Built, "issues: %#v", res.Issues)

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "golden.caddy"))
	require.NoError(t, err)
	assertGoldenCaddy(t, "testdata/golden/honeypot_site_block.caddy", logDir, string(site))

	ss := string(site)
	require.Contains(t, ss, "coraza_waf {")
	require.Contains(t, ss, `@hp_trigger path /honeypot /honeypot/*`)
	require.Contains(t, ss, `import ../assets/signatures/ip.caddy remote_ip`)
	require.Contains(t, ss, `import ../assets/signatures/ua.caddy User-Agent`)
	require.Contains(t, ss, `import ../assets/signatures/ja4.caddy`)
	require.Contains(t, ss, `respond @sig_ip "Forbidden" 403`)
	require.Contains(t, ss, `respond @sig_ua "Forbidden" 403`)
	require.Contains(t, ss, `respond @sig_ja4 "Forbidden" 403`)
	assertHoneypotInsideRouteAfterCoraza(t, ss)
}

func TestBuild_goldenHoneypotSiteObserve(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
honeypot:
  mode: observe
  sites: [golden]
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
		AssetsDir:  filepath.Join(out, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Built, "issues: %#v", res.Issues)

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "golden.caddy"))
	require.NoError(t, err)
	assertGoldenCaddy(t, "testdata/golden/honeypot_site_observe.caddy", logDir, string(site))

	ss := string(site)
	require.Contains(t, ss, `@hp_trigger path /honeypot /honeypot/*`)
	require.Contains(t, ss, "kcaddy-honeypot")
	require.NotContains(t, ss, `@sig_ip`)
	require.NotContains(t, ss, `respond @sig_ua "Forbidden" 403`)
	require.NotContains(t, ss, `respond @sig_ja4 "Forbidden" 403`)
}

func TestBuild_goldenHoneypotSiteHandle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
honeypot:
  mode: block
  sites: [ehandles_05]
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
    honeypot:
      ua_header: X-Original-UA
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
		AssetsDir:  filepath.Join(out, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid, "issues: %#v", res.Issues)
	require.True(t, res.Built)

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "ehandles_05.caddy"))
	require.NoError(t, err)
	assertGoldenCaddy(t, "testdata/golden/honeypot_site_handle.caddy", logDir, string(site))

	ss := string(site)
	require.Contains(t, ss, `import ../assets/signatures/ua.caddy X-Original-UA`)
	corazaIdx := strings.Index(ss, "coraza_waf")
	hpIdx := strings.Index(ss, "@hp_trigger")
	bdIdx := strings.Index(ss, "import ../helpers/headers/default.caddy")
	handleIdx := strings.Index(ss, "handle /special*")
	require.Greater(t, hpIdx, corazaIdx, "honeypot snippet must follow coraza_waf")
	require.Greater(t, bdIdx, hpIdx, "block_directives must follow honeypot snippet")
	require.Greater(t, handleIdx, hpIdx, "handle blocks must follow honeypot snippet")
}

func TestBuild_goldenHoneypotMainAll(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
honeypot:
  mode: block
  sites: all
  ip_source: client_ip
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
  trusted_proxies:
    ranges: [10.0.0.0/8]
    strict: true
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
		AssetsDir:  filepath.Join(out, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid, "issues: %#v", res.Issues)
	require.True(t, res.Built)

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	assertGoldenCaddy(t, "testdata/golden/honeypot_main_all.caddy", logDir, string(main))

	ms := string(main)
	require.Contains(t, ms, "order ja4 first")
	require.Contains(t, ms, "order coraza_waf after ja4")
	require.NotContains(t, ms, "order coraza_waf first")
	require.Contains(t, ms, `import assets/signatures/ip.caddy client_ip`)
	require.Contains(t, ms, `import assets/signatures/ua.caddy User-Agent`)
	require.Contains(t, ms, `import assets/signatures/ja4.caddy`)
	require.Contains(t, ms, "trusted_proxies static 10.0.0.0/8")
	require.Contains(t, ms, "client_ip_headers CloudFront-Viewer-Address X-Forwarded-For True-Client-IP CF-Connecting-IP")
	require.Contains(t, ms, "trusted_proxies_strict")
	servers := ms[strings.Index(ms, "servers {"):]
	tp := strings.Index(servers, "trusted_proxies static")
	lw := strings.Index(servers, "listener_wrappers")
	require.GreaterOrEqual(t, tp, 0)
	require.Greater(t, lw, tp, "trusted_proxies must appear before listener_wrappers")
	assertHoneypotInsideRouteAfterCoraza(t, ms)
}

func TestBuild_signatureListFilesSeedAndPreserve(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	assets := filepath.Join(root, "assets")
	sigDir := filepath.Join(assets, "signatures")
	require.NoError(t, os.MkdirAll(sigDir, 0o750))
	marker := []byte("MARKER_DO_NOT_OVERWRITE\n")
	require.NoError(t, os.WriteFile(filepath.Join(sigDir, "ip.caddy"), marker, 0o644))

	cfg := writeConfig(t, root, validConfigYAML(""))
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     filepath.Join(root, "logs"),
		AssetsDir:  assets,
	})
	require.NoError(t, err)
	require.True(t, res.Built)

	got, err := os.ReadFile(filepath.Join(sigDir, "ip.caddy"))
	require.NoError(t, err)
	require.Equal(t, string(marker), string(got), "existing list file must not be overwritten")

	for _, name := range []string{"ua.caddy", "ja4.caddy"} {
		body, err := os.ReadFile(filepath.Join(sigDir, name))
		require.NoError(t, err, name)
		require.Equal(t, "expression false\n", string(body), name)
	}
	st, err := os.Stat(sigDir)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o750), st.Mode().Perm())
}

func TestBuild_customAssetsDirSignaturePath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	body := `
paths:
  assets: custom
honeypot:
  mode: block
  sites: [golden]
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
  - domains: golden.example.com
    sitename: golden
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
	})
	require.NoError(t, err)
	require.True(t, res.Built, "issues: %#v", res.Issues)

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "golden.caddy"))
	require.NoError(t, err)
	ss := string(site)
	require.Contains(t, ss, `import ../custom/signatures/ip.caddy remote_ip`)
	require.Contains(t, ss, `import ../custom/signatures/ua.caddy User-Agent`)
	require.Contains(t, ss, `import ../custom/signatures/ja4.caddy`)
}

func TestBuild_trustedProxiesStrictFalseOmitsDirective(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	body := `
honeypot:
  mode: observe
  sites: all
  ip_source: client_ip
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
  trusted_proxies:
    ranges: [10.0.0.0/8]
    strict: false
sites:
  - domains: golden.example.com
    sitename: golden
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
		AssetsDir:  filepath.Join(out, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid, "issues: %#v", res.Issues)
	require.True(t, res.Built)

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	ms := string(main)
	require.Contains(t, ms, "trusted_proxies static 10.0.0.0/8")
	require.NotContains(t, ms, "trusted_proxies_strict")
}

func TestBuild_nonParticipatingSiteOmitsHoneypot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	body := `
honeypot:
  mode: block
  sites: [other]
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
  - domains: golden.example.com
    sitename: golden
    headers_template: default
  - domains: other.example.com
    sitename: other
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
		AssetsDir:  filepath.Join(out, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Built, "issues: %#v", res.Issues)

	golden, err := os.ReadFile(filepath.Join(out, "sites-enabled", "golden.caddy"))
	require.NoError(t, err)
	require.NotContains(t, string(golden), "@hp_trigger")
	require.NotContains(t, string(golden), "@sig_ip")

	other, err := os.ReadFile(filepath.Join(out, "sites-enabled", "other.caddy"))
	require.NoError(t, err)
	require.Contains(t, string(other), "@hp_trigger")

	main, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	require.NotContains(t, string(main), "@hp_trigger", ":80 catch-all must not get snippet unless sites: all")
}

func assertGoldenCaddy(t *testing.T, goldenRel, logDir, got string) {
	t.Helper()
	want, err := os.ReadFile(goldenRel)
	require.NoError(t, err)
	wantS := strings.ReplaceAll(string(want), "{{LOG_DIR}}", logDir)
	assert.Equal(t, strings.TrimSpace(wantS), strings.TrimSpace(got))
}

func assertHoneypotInsideRouteAfterCoraza(t *testing.T, body string) {
	t.Helper()
	routeIdx := strings.Index(body, "route {")
	require.GreaterOrEqual(t, routeIdx, 0, "missing route wrap")
	segment := body[routeIdx:]
	coraza := strings.Index(segment, "coraza_waf {")
	hp := strings.Index(segment, "@hp_trigger")
	require.GreaterOrEqual(t, coraza, 0)
	require.GreaterOrEqual(t, hp, 0)
	require.Less(t, coraza, hp, "honeypot snippet must be after coraza_waf inside route")
	end := strings.Index(segment, "\n\t}")
	if end >= 0 {
		require.Less(t, hp, end, "honeypot snippet must be inside route before close")
	}
}
