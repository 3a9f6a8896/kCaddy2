package compilercli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/clientcli"
	"github.com/3a9f6a8896/kcaddy2/app/interfaces/compilercli"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidate_goodAndBad(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	bad := filepath.Join(dir, "bad.yaml")
	require.NoError(t, os.WriteFile(good, []byte(`
paths:
  root: /etc/caddy
helpers:
  headers: {}
  filters: {}
`), 0o644))
	require.NoError(t, os.WriteFile(bad, []byte(`
paths:
  root: relative
helpers:
  headers: {}
  filters: {}
`), 0o644))

	root := &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)

	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetErr(buf)
	root.SetArgs([]string{"validate", "-c", good, "--format", "json"})
	err := root.Execute()
	require.NoError(t, err)
	assert.Equal(t, 0, compilercli.AsExitCode(err))

	buf.Reset()
	root = &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)
	root.SetOut(buf)
	root.SetArgs([]string{"validate", "-c", bad, "--format", "json"})
	err = root.Execute()
	require.Error(t, err)
	assert.Equal(t, 1, compilercli.AsExitCode(err))
	var payload struct {
		Valid  bool                     `json:"valid"`
		Issues []map[string]interface{} `json:"issues"`
	}
	require.NoError(t, json.Unmarshal(buf.Bytes(), &payload))
	assert.False(t, payload.Valid)
	assert.NotEmpty(t, payload.Issues)
}

func TestMgmt_exit2(t *testing.T) {
	root := &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetArgs([]string{"mgmt"})
	err := root.Execute()
	require.Error(t, err)
	assert.Equal(t, 2, compilercli.AsExitCode(err))
	assert.Contains(t, buf.String(), "not implemented")
}

func TestMgmt_helpDisambiguatesMgtGroup(t *testing.T) {
	root := &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetArgs([]string{"mgmt", "--help"})
	err := root.Execute()
	require.NoError(t, err)
	out := buf.String()
	assert.Contains(t, out, "kcaddy mgt")
	assert.Contains(t, out, "management server")
	assert.Contains(t, out, "does not implement")
}

func TestMgmt_fleetExit2(t *testing.T) {
	root := &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetArgs([]string{"mgmt", "fleet"})
	err := root.Execute()
	require.Error(t, err)
	assert.Equal(t, 2, compilercli.AsExitCode(err))
	out := buf.String()
	assert.Contains(t, out, "not implemented")
	assert.NotContains(t, out, "kcaddy-mgt")
}

func TestMgmt_wizardExit2(t *testing.T) {
	root := &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetArgs([]string{"mgmt", "wizard"})
	err := root.Execute()
	require.Error(t, err)
	assert.Equal(t, 2, compilercli.AsExitCode(err))
	out := buf.String()
	assert.Contains(t, out, "not implemented")
	assert.NotContains(t, out, "kcaddy-mgt")
}

func TestMgmt_analyticsPath(t *testing.T) {
	want := filepath.Join(t.TempDir(), "analytics.duckdb")
	t.Setenv("KCADDY_ANALYTICS_DB_PATH", want)

	root := &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetArgs([]string{"mgmt", "analytics"})
	err := root.Execute()
	require.NoError(t, err)
	assert.Equal(t, 0, compilercli.AsExitCode(err))
	assert.Contains(t, buf.String(), want)
}

func TestSchemaExport(t *testing.T) {
	root := &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetArgs([]string{"schema", "export"})
	err := root.Execute()
	require.NoError(t, err)
	assert.Contains(t, buf.String(), `"$schema"`)
	assert.Contains(t, buf.String(), "helpers")
}

func TestStatusUnchanged(t *testing.T) {
	root := &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)
	// status still registered
	found := false
	for _, c := range root.Commands() {
		if c.Name() == "status" {
			found = true
		}
	}
	assert.True(t, found)
}

func emitConfigYAML(outRoot string) string {
	return fmt.Sprintf(`
paths:
  root: %q
helpers:
  headers:
    default:
      set:
        - "Server: nginx"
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
`, outRoot)
}

func execBuild(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "kcaddy"}
	clientcli.Register(root)
	compilercli.Register(root)
	buf := &bytes.Buffer{}
	root.SetOut(buf)
	root.SetErr(buf)
	root.SetArgs(args)
	err := root.Execute()
	return buf.String(), err
}

func TestBuild_emitsTreeAndSkipsUnchanged(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	cfg := filepath.Join(dir, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(cfg, []byte(emitConfigYAML(out)), 0o644))

	outStr, err := execBuild(t, "build", "-c", cfg, "--format", "json")
	require.NoError(t, err)
	assert.Equal(t, 0, compilercli.AsExitCode(err))

	var first struct {
		Valid    bool            `json:"valid"`
		Built    bool            `json:"built"`
		Skipped  bool            `json:"skipped"`
		Deferred json.RawMessage `json:"deferred"`
		Issues   []any           `json:"issues"`
	}
	require.NoError(t, json.Unmarshal([]byte(outStr), &first))
	assert.True(t, first.Valid)
	assert.True(t, first.Built)
	assert.False(t, first.Skipped)
	assert.Nil(t, first.Deferred)
	assert.Empty(t, first.Issues)

	require.FileExists(t, filepath.Join(out, "Caddyfile"))
	require.DirExists(t, filepath.Join(out, "helpers"))
	require.FileExists(t, filepath.Join(out, "helpers", "headers", "default.caddy"))
	require.FileExists(t, filepath.Join(out, "sites-enabled", "main.caddy"))
	require.FileExists(t, filepath.Join(dir, ".kcaddy_state"))

	caddyPath := filepath.Join(out, "Caddyfile")
	before, err := os.Stat(caddyPath)
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)

	outStr, err = execBuild(t, "build", "-c", cfg, "--format", "json")
	require.NoError(t, err)
	assert.Equal(t, 0, compilercli.AsExitCode(err))

	var second struct {
		Valid   bool `json:"valid"`
		Built   bool `json:"built"`
		Skipped bool `json:"skipped"`
	}
	require.NoError(t, json.Unmarshal([]byte(outStr), &second))
	assert.True(t, second.Valid)
	assert.False(t, second.Built)
	assert.True(t, second.Skipped)

	after, err := os.Stat(caddyPath)
	require.NoError(t, err)
	assert.Equal(t, before.ModTime(), after.ModTime())
}

func TestBuild_invalidLeavesPriorTree(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	cfg := filepath.Join(dir, "kcaddy.yaml")
	require.NoError(t, os.WriteFile(cfg, []byte(emitConfigYAML(out)), 0o644))

	_, err := execBuild(t, "build", "-c", cfg, "--format", "json")
	require.NoError(t, err)

	marker := "PRIOR_TREE_MARKER\n"
	caddyPath := filepath.Join(out, "Caddyfile")
	require.NoError(t, os.WriteFile(caddyPath, []byte(marker), 0o644))
	hdrPath := filepath.Join(out, "helpers", "headers", "default.caddy")
	priorHdr, err := os.ReadFile(hdrPath)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(cfg, []byte(`
paths:
  root: relative
helpers:
  headers: {}
  filters: {}
`), 0o644))

	outStr, err := execBuild(t, "build", "-c", cfg, "--format", "json")
	require.Error(t, err)
	assert.Equal(t, 1, compilercli.AsExitCode(err))

	var payload struct {
		Valid  bool  `json:"valid"`
		Built  bool  `json:"built"`
		Issues []any `json:"issues"`
	}
	require.NoError(t, json.Unmarshal([]byte(outStr), &payload))
	assert.False(t, payload.Valid)
	assert.False(t, payload.Built)
	assert.NotEmpty(t, payload.Issues)

	got, err := os.ReadFile(caddyPath)
	require.NoError(t, err)
	assert.Equal(t, marker, string(got))
	gotHdr, err := os.ReadFile(hdrPath)
	require.NoError(t, err)
	assert.Equal(t, priorHdr, gotHdr)
}

func TestBuild_missingConfigExit2(t *testing.T) {
	dir := t.TempDir()
	_, err := execBuild(t, "build", "-c", filepath.Join(dir, "missing.yaml"))
	require.Error(t, err)
	assert.Equal(t, 2, compilercli.AsExitCode(err))
}
