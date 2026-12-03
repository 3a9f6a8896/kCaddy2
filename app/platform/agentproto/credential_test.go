package agentproto_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashTokenVerify(t *testing.T) {
	t.Parallel()

	token, err := agentproto.GenerateToken()
	require.NoError(t, err)
	require.NotEmpty(t, token)

	hash := agentproto.HashToken(token, "pepper-1")
	assert.True(t, agentproto.VerifyTokenHash(token, "pepper-1", hash))
	assert.False(t, agentproto.VerifyTokenHash(token, "pepper-2", hash), "different pepper must not verify")
	assert.False(t, agentproto.VerifyTokenHash("wrong-token", "pepper-1", hash), "wrong token must not verify")
}

func TestGenerateTokenUnique(t *testing.T) {
	t.Parallel()

	a, err := agentproto.GenerateToken()
	require.NoError(t, err)
	b, err := agentproto.GenerateToken()
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
}

func TestChallengeProofRoundTrip(t *testing.T) {
	t.Parallel()

	challenge, err := agentproto.GenerateChallenge()
	require.NoError(t, err)
	require.NotEmpty(t, challenge)

	proof := agentproto.ComputeProof("secret-token", challenge)
	assert.True(t, agentproto.VerifyProof("secret-token", challenge, proof))
	assert.False(t, agentproto.VerifyProof("secret-token", challenge, "deadbeef"), "wrong proof must fail")
	assert.False(t, agentproto.VerifyProof("other-token", challenge, proof), "wrong token must fail")

	other, err := agentproto.GenerateChallenge()
	require.NoError(t, err)
	assert.False(t, agentproto.VerifyProof("secret-token", other, proof), "proof must not verify against a different challenge (anti-replay)")
}
