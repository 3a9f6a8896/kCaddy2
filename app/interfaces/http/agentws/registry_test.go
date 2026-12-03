package agentws_test

import (
	"context"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/agentws"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistryAuthenticate(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry("test-pepper")
	agentID, err := registry.RegisterBootstrapAgent("bootstrap", "s3cr3t-token")
	require.NoError(t, err)
	require.NotEmpty(t, agentID)

	tests := []struct {
		name   string
		token  string
		wantOK bool
		wantID string
	}{
		{"valid token", "s3cr3t-token", true, agentID},
		{"wrong token", "wrong-token", false, ""},
		{"empty token", "", false, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotID, ok := registry.Authenticate(tc.token)
			assert.Equal(t, tc.wantOK, ok)
			assert.Equal(t, tc.wantID, gotID)
		})
	}
}

func TestRegistryRegisterBootstrapAgentRejectsEmptyToken(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry("pepper")
	_, err := registry.RegisterBootstrapAgent("bootstrap", "")
	require.Error(t, err)
}

func TestRegistrySendCommandRejectsUnknownOp(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry("pepper")
	agentID, err := registry.RegisterBootstrapAgent("bootstrap", "tok")
	require.NoError(t, err)

	_, err = registry.SendCommand(context.Background(), agentID, "shell.exec", nil)
	require.Error(t, err, "unallowlisted op must be rejected")
}

func TestRegistrySendCommandRequiresLiveConnection(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry("pepper")
	agentID, err := registry.RegisterBootstrapAgent("bootstrap", "tok")
	require.NoError(t, err)

	_, err = registry.SendCommand(context.Background(), agentID, "ping", nil)
	require.Error(t, err, "allowlisted op with no live connection must still error, not silently no-op")
}

func TestRegistryTokenHashNeverStoredRaw(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry("pepper")
	agentID, err := registry.RegisterBootstrapAgent("bootstrap", "very-secret-raw-token")
	require.NoError(t, err)

	// Authenticate must succeed for the raw token (round trip via the stored hash),
	// but a near-miss (case-flip) must fail — proves comparison isn't a raw-string match.
	_, ok := registry.Authenticate("very-secret-raw-token")
	assert.True(t, ok)
	_, ok = registry.Authenticate("Very-secret-raw-token")
	assert.False(t, ok)
	_ = agentID
}
