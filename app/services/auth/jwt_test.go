package auth

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"
)

func TestValidateTOTP(t *testing.T) {
	key, err := GenerateTOTPForUser("admin")
	require.NoError(t, err)
	code, err := totp.GenerateCode(key.Secret(), time.Now().UTC())
	require.NoError(t, err)
	require.True(t, ValidateTOTP(key.Secret(), code))
	require.True(t, ValidateTOTP(key.Secret(), " "+code+" "))
	require.False(t, ValidateTOTP(key.Secret(), "000000"))
}
