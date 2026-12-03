package cli

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestRoot(t *testing.T) *cobra.Command {
	t.Helper()
	root := &cobra.Command{Use: "kcaddy"}
	require.NoError(t, RegisterMgt(root))
	return root
}

func TestRegisterMgt_commandSet(t *testing.T) {
	root := newTestRoot(t)
	mgt, _, err := root.Find([]string{"mgt"})
	require.NoError(t, err)
	names := map[string]bool{}
	for _, c := range mgt.Commands() {
		names[c.Name()] = true
	}
	for _, want := range []string{"serve", "db", "new", "healthcheck"} {
		assert.True(t, names[want], "mgt %s missing", want)
	}
	assert.NotNil(t, mgt.PersistentFlags().Lookup("config"), "--config is scoped to mgt")
	assert.Nil(t, root.PersistentFlags().Lookup("config"), "--config must not be a root flag")
}

func TestServe_missingExplicitConfig(t *testing.T) {
	cmd := newTestRoot(t)

	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"mgt", "serve", "--config", "/nonexistent/kcaddy.yaml"})

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}
