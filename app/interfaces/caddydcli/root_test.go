package caddydcli_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/caddydcli"
	"github.com/stretchr/testify/require"
)

func TestNewRunCmd(t *testing.T) {
	cmd := caddydcli.NewRunCmd()
	require.Equal(t, "run", cmd.Use)
	require.NotNil(t, cmd.Flags().Lookup("config"))
	require.NotNil(t, cmd.Flags().Lookup("caddy-bin"))
	require.NotNil(t, cmd.Flags().Lookup("peer-cred"))
}

func TestRun_requiresConfig(t *testing.T) {
	cmd := caddydcli.NewRunCmd()
	cmd.SetArgs(nil)
	err := cmd.Execute()
	require.Error(t, err)
	require.Contains(t, err.Error(), "--config is required")
}
