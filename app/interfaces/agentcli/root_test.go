package agentcli_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/agentcli"
	"github.com/stretchr/testify/assert"
)

func TestNewRunCmd(t *testing.T) {
	cmd := agentcli.NewRunCmd()
	assert.Equal(t, "run", cmd.Use)
	assert.NotNil(t, cmd.Flags().Lookup("peer-cred"))
	assert.NotEmpty(t, cmd.Short)
}
