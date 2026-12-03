package caddycompile_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddycompile"
	"github.com/stretchr/testify/require"
)

func writeConfig(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	return path
}

func validConfigYAML(headerValue string) string {
	if headerValue == "" {
		headerValue = "nginx"
	}
	return `
helpers:
  headers:
    default:
      set:
        - "Server: ` + headerValue + `"
      strip:
        - "X-Powered-By"
      defer: true
  filters:
    block_bots:
      type: blacklist
      kind: ua
      list:
        - "curl"
  matchers:
    hostex:
      - host: example.com
  reverse_proxy:
    app:
      uri: http://127.0.0.1:8080
      matcher: "*"
Caddyfile:
  import_folders: ["sites-enabled"]
  headers_template: default
  filters_templates: ["block_bots"]
sites:
  - domains: example.com
    sitename: main
    headers_template: default
    reverse_proxy_template: app
`
}

func TestBuild_forceWritesTree(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := writeConfig(t, root, validConfigYAML(""))
	out := filepath.Join(root, "out")
	www := filepath.Join(root, "www")

	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     www,
		LogDir:     filepath.Join(root, "logs"),
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid)
	require.True(t, res.Built)
	require.False(t, res.Skipped)
	require.Empty(t, res.Issues)

	require.FileExists(t, filepath.Join(out, "Caddyfile"))
	require.FileExists(t, filepath.Join(out, "helpers", "headers", "default.caddy"))
	require.FileExists(t, filepath.Join(out, "helpers", "filters", "block_bots.caddy"))
	require.FileExists(t, filepath.Join(out, "helpers", "matchers", "hostex.caddy"))
	require.FileExists(t, filepath.Join(out, "helpers", "reverse_proxy", "app.caddy"))
	require.FileExists(t, filepath.Join(out, "sites-enabled", "main.caddy"))
	require.FileExists(t, filepath.Join(root, ".kcaddy_state"))

	hdr, err := os.ReadFile(filepath.Join(out, "helpers", "headers", "default.caddy"))
	require.NoError(t, err)
	require.Contains(t, string(hdr), `Server "nginx"`)
	require.Contains(t, string(hdr), "-X-Powered-By")
}

func TestBuild_unchangedHashSkips(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := writeConfig(t, root, validConfigYAML(""))
	out := filepath.Join(root, "out")
	opts := caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     filepath.Join(root, "logs"),
		AssetsDir:  filepath.Join(root, "assets"),
	}
	_, err := caddycompile.Build(opts)
	require.NoError(t, err)

	caddyPath := filepath.Join(out, "Caddyfile")
	before, err := os.Stat(caddyPath)
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)

	opts.Force = false
	res, err := caddycompile.Build(opts)
	require.NoError(t, err)
	require.True(t, res.Valid)
	require.True(t, res.Skipped)
	require.False(t, res.Built)

	after, err := os.Stat(caddyPath)
	require.NoError(t, err)
	require.Equal(t, before.ModTime(), after.ModTime())
}

func TestBuild_refusesWriteWhenInvalid(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := writeConfig(t, root, "helpers:\n  headers: {}\n  filters: {}\nbad: 1\n")
	out := filepath.Join(root, "out")
	res, err := caddycompile.Build(caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
	})
	require.NoError(t, err)
	require.False(t, res.Valid)
	require.False(t, res.Built)
	require.NotEmpty(t, res.Issues)
	_, err = os.Stat(filepath.Join(out, "Caddyfile"))
	require.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(root, ".kcaddy_state"))
	require.True(t, os.IsNotExist(err))
}

func TestBuild_midFailLeavesPriorTree(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	assets := filepath.Join(root, "assets")
	require.NoError(t, os.MkdirAll(assets, 0o755))
	cfgBody := `
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters:
    from_file:
      type: blacklist
      kind: ip
      list_file: ips.txt
  matchers: {}
  reverse_proxy: {}
Caddyfile:
  import_folders: ["sites-enabled"]
  filters_templates: ["from_file"]
sites: []
`
	require.NoError(t, os.WriteFile(filepath.Join(assets, "ips.txt"), []byte("10.0.0.1\n"), 0o644))
	cfg := writeConfig(t, root, cfgBody)
	out := filepath.Join(root, "out")
	opts := caddycompile.Options{
		ConfigPath: cfg,
		Force:      true,
		OutputRoot: out,
		WWWDir:     filepath.Join(root, "www"),
		LogDir:     filepath.Join(root, "logs"),
		AssetsDir:  assets,
	}
	res, err := caddycompile.Build(opts)
	require.NoError(t, err)
	require.True(t, res.Built)

	marker := "PRIOR_TREE_MARKER"
	require.NoError(t, os.WriteFile(filepath.Join(out, "Caddyfile"), []byte(marker+"\n"), 0o644))
	priorHdr := filepath.Join(out, "helpers", "headers", "default.caddy")
	priorBytes, err := os.ReadFile(priorHdr)
	require.NoError(t, err)

	// Remove list_file so next force rebuild fails mid-generate (before publish).
	require.NoError(t, os.Remove(filepath.Join(assets, "ips.txt")))
	_, err = caddycompile.Build(opts)
	require.Error(t, err)

	got, err := os.ReadFile(filepath.Join(out, "Caddyfile"))
	require.NoError(t, err)
	require.Equal(t, marker+"\n", string(got))
	gotHdr, err := os.ReadFile(priorHdr)
	require.NoError(t, err)
	require.Equal(t, priorBytes, gotHdr)
}

func TestBuild_injectionDoesNotRawBreakDirectives(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	// YAML uses single-quoted scalars; '' is an escaped single quote.
	body := `
helpers:
  headers:
    default:
      set:
        - 'Server: evil"} respond "pwned'
      strip:
        - "X-Powered-By"
      defer: true
  filters:
    block_bots:
      type: blacklist
      kind: ua
      list:
        - "curl"
  matchers:
    hostex:
      - host: example.com
  reverse_proxy:
    app:
      uri: http://127.0.0.1:8080
      matcher: "*"
Caddyfile:
  import_folders: ["sites-enabled"]
  headers_template: default
sites:
  - domains: 'ex.com { respond x'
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
		LogDir:     filepath.Join(root, "logs"),
		AssetsDir:  filepath.Join(root, "assets"),
	})
	require.NoError(t, err)
	require.True(t, res.Valid, "issues: %#v", res.Issues)
	require.True(t, res.Built, "skipped=%v issues=%#v", res.Skipped, res.Issues)

	hdr, err := os.ReadFile(filepath.Join(out, "helpers", "headers", "default.caddy"))
	require.NoError(t, err)
	hs := string(hdr)
	require.Contains(t, hs, `Server "`)
	require.Contains(t, hs, `\"`)
	require.NotContains(t, hs, "\nrespond \"pwned")
	require.True(t, strings.HasSuffix(strings.TrimSpace(hs), "}"))

	site, err := os.ReadFile(filepath.Join(out, "sites-enabled", "main.caddy"))
	require.NoError(t, err)
	ss := string(site)
	require.NotContains(t, ss, "respond x")
	require.Contains(t, ss, "ex.com")
}

// Regression: reverse_proxy snippets must import ../matchers/<key>.caddy (Jinja parity).
// Broken pongo2 chain produced ../matchers/helpers/matchers/<key>.caddy and Caddy refused to start.
func TestBuild_reverseProxyMatchersImportRelativePath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	body := `
helpers:
  headers:
    default:
      set: ["Server: nginx"]
  filters: {}
  matchers:
    all_4xx_errors:
      - status: "4xx"
    all_errors:
      - status: "4xx 5xx"
  reverse_proxy:
    upstream:
      uri: https://backend:8443
      matchers_templates:
        - all_4xx_errors
        - all_errors
      transport:
        mode: http
        tls_insecure_skip_verify: true
Caddyfile:
  import_folders: ["sites-enabled"]
  headers_template: default
sites:
  - domains: example.com
    sitename: main
    headers_template: default
    reverse_proxy_template: upstream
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
	require.True(t, res.Valid, "issues: %#v", res.Issues)
	require.True(t, res.Built)

	rp, err := os.ReadFile(filepath.Join(out, "helpers", "reverse_proxy", "upstream.caddy"))
	require.NoError(t, err)
	got := string(rp)
	require.Contains(t, got, "import ../matchers/all_4xx_errors.caddy")
	require.Contains(t, got, "import ../matchers/all_errors.caddy")
	require.NotContains(t, got, "import ../matchers/helpers/matchers/")
}
