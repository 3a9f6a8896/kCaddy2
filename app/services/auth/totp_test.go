package auth

import (
	"net/url"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"
)

func TestTOTPKeyFromSecretMatchesGeneratedKey(t *testing.T) {
	t.Parallel()

	original, err := GenerateTOTPForUser("admin")
	require.NoError(t, err)

	rebuilt, err := TOTPKeyFromSecret("admin", original.Secret())
	require.NoError(t, err)
	require.Equal(t, original.Secret(), rebuilt.Secret())
	require.Equal(t, original.URL(), rebuilt.URL())
}

func TestValidateTOTPAcceptsCodeFromStoredSecret(t *testing.T) {
	t.Parallel()

	key, err := GenerateTOTPForUser("admin")
	require.NoError(t, err)

	rebuilt, err := TOTPKeyFromSecret("admin", key.Secret())
	require.NoError(t, err)

	code, err := totp.GenerateCode(rebuilt.Secret(), time.Now().UTC())
	require.NoError(t, err)
	require.True(t, ValidateTOTP(rebuilt.Secret(), code))
	require.True(t, ValidateTOTPForAccount("admin", key.Secret(), code))
}

func TestValidateTOTPForAccountAcceptsCodeFromOtpauthSecret(t *testing.T) {
	t.Parallel()

	key, err := GenerateTOTPForUser("admin")
	require.NoError(t, err)

	parsed, err := url.Parse(key.URL())
	require.NoError(t, err)
	uriSecret := parsed.Query().Get("secret")
	require.NotEmpty(t, uriSecret)

	code, err := totp.GenerateCode(uriSecret, time.Now().UTC())
	require.NoError(t, err)
	require.True(t, ValidateTOTPForAccount("admin", key.Secret(), code))
}

func TestValidateTOTPRejectsMismatchedEnrollmentSecret(t *testing.T) {
	t.Parallel()

	first, err := GenerateTOTPForUser("admin")
	require.NoError(t, err)
	second, err := GenerateTOTPForUser("admin")
	require.NoError(t, err)

	code, err := totp.GenerateCode(first.Secret(), time.Now().UTC())
	require.NoError(t, err)
	require.False(t, ValidateTOTP(second.Secret(), code))
}
