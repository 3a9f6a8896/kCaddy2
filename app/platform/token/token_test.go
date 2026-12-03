package token

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSignAndParseAccessToken(t *testing.T) {
	userID := uuid.New()
	sessID := uuid.New()
	exp := time.Now().UTC().Add(time.Hour)

	tok, err := SignAccessToken(userID, sessID, []string{"admin"}, exp)
	require.NoError(t, err)

	parsedUser, parsedSess, err := ParseAccessToken(tok)
	require.NoError(t, err)
	require.Equal(t, userID, parsedUser)
	require.Equal(t, sessID, parsedSess)
}

func TestJWTKeySourceEphemeral(t *testing.T) {
	t.Setenv("KCADDY_JWT_PRIVATE_KEY", "")
	t.Setenv("KCADDY_ENV", "development")
	jwtKeyOnce = sync.Once{}
	jwtPrivate = nil
	jwtPublic = nil
	require.Equal(t, "ephemeral", JWTKeySource())
}
