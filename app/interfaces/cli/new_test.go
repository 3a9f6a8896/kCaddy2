package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCmd_StandaloneFlagOrthogonal(t *testing.T) {
	cmd := newTestRoot(t)

	newCmd, _, err := cmd.Find([]string{"mgt", "new"})
	require.NoError(t, err)
	require.NotNil(t, newCmd)

	f := newCmd.Flags().Lookup("standalone")
	require.NotNil(t, f, "--standalone flag must exist")
	assert.Equal(t, "false", f.DefValue)

	edition := newCmd.Flags().Lookup("edition")
	require.NotNil(t, edition)
	assert.Contains(t, edition.Usage, "orthogonal")

	assert.Contains(t, newCmd.Long, "orthogonal")
	assert.Contains(t, newCmd.Long, "--standalone")
	assert.Contains(t, newCmd.Long, "Not production-ready")
}

func TestNewCmd_RequiresOut(t *testing.T) {
	cmd := newTestRoot(t)

	var errBuf bytes.Buffer
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&errBuf)
	cmd.SetArgs([]string{"mgt", "new", "--standalone"})

	err := cmd.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--out is required")
}
