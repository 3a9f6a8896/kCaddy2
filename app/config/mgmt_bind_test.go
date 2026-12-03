package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsLoopbackListenHost(t *testing.T) {
	assert.True(t, IsLoopbackListenHost("127.0.0.1"))
	assert.True(t, IsLoopbackListenHost("::1"))
	assert.True(t, IsLoopbackListenHost("localhost"))
	assert.False(t, IsLoopbackListenHost("0.0.0.0"))
	assert.False(t, IsLoopbackListenHost("::"))
	assert.False(t, IsLoopbackListenHost("192.168.1.1"))
	assert.False(t, IsLoopbackListenHost(""))
}

func TestCheckAuthlessMgmtBind(t *testing.T) {
	require.NoError(t, CheckAuthlessMgmtBind("127.0.0.1"))
	require.Error(t, CheckAuthlessMgmtBind("0.0.0.0"))

	t.Setenv("KCADDY_MGMT_ALLOW_NON_LOOPBACK", "1")
	require.NoError(t, CheckAuthlessMgmtBind("0.0.0.0"))
	_ = os.Unsetenv("KCADDY_MGMT_ALLOW_NON_LOOPBACK")
}

func TestMgmtFsMutationsBind(t *testing.T) {
	assert.True(t, MgmtFsMutationsAllowed("127.0.0.1"))
	assert.False(t, MgmtFsMutationsAllowed("0.0.0.0"))
	require.Error(t, CheckMgmtFsMutationsBind("0.0.0.0"))

	t.Setenv(EnvMgmtAllowFSMutations, "1")
	assert.True(t, MgmtFsMutationsAllowed("0.0.0.0"))
	require.NoError(t, CheckMgmtFsMutationsBind("0.0.0.0"))
	assert.True(t, MgmtFsMutationsEscapeActive("0.0.0.0"))
	_ = os.Unsetenv(EnvMgmtAllowFSMutations)
}
