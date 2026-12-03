package kcaddycli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/kcaddycli"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRoot(t *testing.T) *cobra.Command {
	t.Helper()
	root, err := kcaddycli.NewRootCmd()
	require.NoError(t, err)
	return root
}

func childNames(c *cobra.Command) []string {
	var out []string
	for _, k := range c.Commands() {
		out = append(out, k.Name())
	}
	return out
}

func TestCommandTree_matchesPlanLayout(t *testing.T) {
	root := newRoot(t)

	assert.Equal(t, "kcaddy", root.Name())

	top := childNames(root)
	for _, want := range []string{"mgt", "agent", "caddy", "auth", "status", "validate", "build", "schema", "mgmt", "completion", "version", "help"} {
		assert.Contains(t, top, want)
	}
	for _, gone := range []string{"serve", "run", "kcaddyd", "kcaddyctl", "kcaddy-mgt", "kcaddy-agent"} {
		assert.NotContains(t, top, gone)
	}

	groups := map[string][]string{
		"mgt":   {"serve", "db", "new", "healthcheck"},
		"agent": {"run"},
		"caddy": {"run", "status", "start", "reload", "restart", "stop", "processes"},
	}
	for name, want := range groups {
		c, _, err := root.Find([]string{name})
		require.NoError(t, err)
		assert.ElementsMatch(t, want, childNames(c), "group %s", name)
	}
}

func TestCommandTree_topLevelOrderFollowsPlan(t *testing.T) {
	names := childNames(newRoot(t))
	idx := func(n string) int {
		for i, v := range names {
			if v == n {
				return i
			}
		}
		return -1
	}
	order := []string{"mgt", "agent", "caddy", "auth", "status", "validate", "build", "schema", "mgmt"}
	for i := 1; i < len(order); i++ {
		assert.Less(t, idx(order[i-1]), idx(order[i]), "%s before %s", order[i-1], order[i])
	}
}

func hasFlag(c *cobra.Command, name string) bool {
	return c.Flags().Lookup(name) != nil || c.PersistentFlags().Lookup(name) != nil
}

func TestRootFlags(t *testing.T) {
	root := newRoot(t)
	for _, f := range []string{"server", "no-color", "force-color", "plain"} {
		assert.NotNil(t, root.PersistentFlags().Lookup(f), "root flag --%s", f)
	}
	assert.Nil(t, root.PersistentFlags().Lookup("config"), "--config must stay scoped")

	scoped := [][]string{{"mgt"}, {"caddy", "run"}, {"validate"}, {"build"}}
	for _, path := range scoped {
		c, _, err := root.Find(path)
		require.NoError(t, err)
		assert.True(t, hasFlag(c, "config"), "%v has --config", path)
	}
	for _, path := range [][]string{{"agent", "run"}, {"status"}, {"caddy", "status"}} {
		c, _, err := root.Find(path)
		require.NoError(t, err)
		assert.False(t, hasFlag(c, "config"), "%v has no --config", path)
	}
}

func TestRootHelp_sections(t *testing.T) {
	var out bytes.Buffer
	code := kcaddycli.Run([]string{"--plain", "help"}, &out, &out)
	require.Equal(t, 0, code)
	h := out.String()
	for _, want := range []string{"KCADDY2", "redirection forge", "Subcommands", "General flags", "Complementary", "--server", "--no-color", "--force-color", "--plain", "completion", "version"} {
		assert.Contains(t, h, want)
	}
}

func TestVersion(t *testing.T) {
	var out bytes.Buffer
	require.Equal(t, 0, kcaddycli.Run([]string{"--plain", "version"}, &out, &out))
	assert.Contains(t, out.String(), "kcaddy")
	assert.Contains(t, out.String(), kcaddycli.Version)
	assert.Contains(t, out.String(), "(commit "+kcaddycli.Commit+", built "+kcaddycli.Date+")")
}

func TestCompletion_namesSingleBinary(t *testing.T) {
	var out bytes.Buffer
	require.Equal(t, 0, kcaddycli.Run([]string{"completion", "bash"}, &out, &out))
	assert.Contains(t, out.String(), "kcaddy")
	assert.NotContains(t, out.String(), "kcaddyctl")
	assert.NotContains(t, out.String(), "kcaddy-mgt")
}

func TestRun_exitCodes(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	bad := filepath.Join(dir, "bad.yaml")
	require.NoError(t, os.WriteFile(good, []byte("paths:\n  root: /etc/caddy\nhelpers:\n  headers: {}\n  filters: {}\n"), 0o644))
	require.NoError(t, os.WriteFile(bad, []byte("paths:\n  root: relative\nhelpers:\n  headers: {}\n  filters: {}\n"), 0o644))

	cases := []struct {
		name string
		args []string
		code int
	}{
		{"valid", []string{"validate", "--config", good}, 0},
		{"invalid", []string{"validate", "--config", bad}, 1},
		{"missing file", []string{"validate", "--config", filepath.Join(dir, "nope.yaml")}, 2},
		{"mgmt bare", []string{"mgmt"}, 2},
		{"mgmt fleet", []string{"mgmt", "fleet"}, 2},
		{"unknown command", []string{"definitely-not-a-command"}, 2},
		{"schema export", []string{"schema", "export"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			assert.Equal(t, tc.code, kcaddycli.Run(tc.args, &stdout, &stderr))
		})
	}
}

func TestRun_stderrMessages(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := kcaddycli.Run([]string{"validate", "--config", "/nonexistent/kcaddy.yaml"}, &stdout, &stderr)
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr.String(), "no such file")

	stdout.Reset()
	stderr.Reset()
	code = kcaddycli.Run([]string{"mgmt"}, &stdout, &stderr)
	assert.Equal(t, 2, code)
	assert.Empty(t, stderr.String(), "mgmt stub message is already on stdout")
	assert.Contains(t, stdout.String(), "not implemented")
}
