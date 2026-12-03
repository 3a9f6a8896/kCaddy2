package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func soloConfig(t *testing.T) *config.Config {
	t.Helper()
	data := config.DefaultYAML()
	cfg, err := config.Parse(data)
	require.NoError(t, err)
	cfg.AuthMode = config.AuthModeSolo
	return cfg
}

// TestSoloAuthMode_WebAuthnAndTotpRoutesAbsent asserts solo mode removes
// WebAuthn/TOTP profile routes and the TOTP second-factor auth route entirely
// (404 if hit — routes are not registered).
func TestSoloAuthMode_WebAuthnAndTotpRoutesAbsent(t *testing.T) {
	srv := httpapi.New(soloConfig(t), zap.NewNop())
	h := srv.Handler()

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/auth/second-factor"},
		{http.MethodPost, "/api/v1/profile/passkeys/register/begin"},
		{http.MethodPost, "/api/v1/profile/passkeys/register/finish"},
		{http.MethodPost, "/api/v1/profile/totp/enroll"},
		{http.MethodPost, "/api/v1/profile/totp/confirm"},
		{http.MethodGet, "/api/v1/profile/two-factor-devices"},
	}

	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code, "%s %s", tc.method, tc.path)
	}
}

// TestSoloAuthMode_CoreAuthRoutesPresent pins that solo still serves password login.
func TestSoloAuthMode_CoreAuthRoutesPresent(t *testing.T) {
	srv := httpapi.New(soloConfig(t), zap.NewNop())
	h := srv.Handler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	h.ServeHTTP(rec, req)
	assert.NotEqual(t, http.StatusNotFound, rec.Code)
}
