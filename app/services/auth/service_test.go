package auth_test

import (
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLogin_InvalidCredentials(t *testing.T) {
	svc := auth.NewMemoryService()
	_, err := svc.Login(api.LoginRequest{Username: "admin", Password: "wrong"})
	require.ErrorIs(t, err, auth.ErrInvalidCredentials)
}

func TestLogin_ForcedReset(t *testing.T) {
	svc := auth.NewMemoryService()
	result, err := svc.Login(api.LoginRequest{Username: "reset", Password: "password"})
	require.NoError(t, err)
	assert.Equal(t, api.PasswordResetRequired, result.Status)
	require.NotNil(t, result.ResetToken)
}
