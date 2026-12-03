package clientcli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAuthLogin_RequiresServerFlag(t *testing.T) {
	cmd := NewRootCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)
	cmd.SetArgs([]string{"auth", "login", "--api-key", "secret"})

	err := cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "--server is required")
}

func TestRootCmd_ServerFlagDefaultsEmpty(t *testing.T) {
	cmd := NewRootCmd()
	f := cmd.PersistentFlags().Lookup("server")
	require.NotNil(t, f)
	require.Equal(t, "", f.DefValue)
}
