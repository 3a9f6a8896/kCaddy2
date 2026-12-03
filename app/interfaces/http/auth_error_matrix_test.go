package httpapi_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// authErrorMatrixTest documents every auth error → HTTP response mapping that
// the adapters must preserve through structural moves (P7).
//
// Each test is the oracle for the port error taxonomy MUST reproduce
// these exact (status, code, message) tuples. Changing a tuple = a breaking
// security change — it requires an explicit decision, not a silent refactor.
//
// The anti-enumeration invariant is documented inline where it applies.

// errSentinel is a sentinel that is NOT one of the auth.Err* values.
var errSentinel = errors.New("unexpected internal detail: connection refused port 5432")

// --- Login error matrix ---

func TestLogin_AccountLocked_Is423(t *testing.T) {
	w := httptest.NewRecorder()
	r := newJSON(t, `{"username":"u","password":"p"}`)
	newHandlerWithAuth(t, &stubAuth{loginErr: auth.ErrAccountLocked}).Login(w, r)
	assertError(t, w, http.StatusLocked, "account_locked")
}

func TestLogin_InvalidCredentials_Is401(t *testing.T) {
	w := httptest.NewRecorder()
	r := newJSON(t, `{"username":"u","password":"p"}`)
	newHandlerWithAuth(t, &stubAuth{loginErr: auth.ErrInvalidCredentials}).Login(w, r)
	assertError(t, w, http.StatusUnauthorized, "invalid_credentials")
}

func TestLogin_UnexpectedError_Is500_NoInternalLeak(t *testing.T) {
	w := httptest.NewRecorder()
	r := newJSON(t, `{"username":"u","password":"p"}`)
	newHandlerWithAuth(t, &stubAuth{loginErr: errSentinel}).Login(w, r)
	assertError(t, w, http.StatusInternalServerError, "internal_error")
	// SECURITY INVARIANT: the raw error string must never appear in the response body.
	body := w.Body.String()
	assert.NotContains(t, body, "connection refused")
	assert.NotContains(t, body, "port 5432")
}

// --- ForcedPasswordReset error matrix ---

// TestForcedPasswordReset_InvalidResetToken is the anti-enumeration invariant:
// ErrInvalidResetToken MUST map to 401/invalid_credentials — not to a 4xx that
// reveals that the token format or existence was wrong. (R7/P7)
func TestForcedPasswordReset_InvalidResetToken_Is401_AntiEnum(t *testing.T) {
	w := httptest.NewRecorder()
	r := newJSON(t, `{"reset_token":"bad","new_password":"x"}`)
	newHandlerWithAuth(t, &stubAuth{resetErr: auth.ErrInvalidResetToken}).ForcedPasswordReset(w, r)
	assertError(t, w, http.StatusUnauthorized, "invalid_credentials")
	// Must NOT say "token" or "reset" — that leaks the token-invalidity reason.
	body := w.Body.String()
	assert.NotContains(t, strings.ToLower(body), "token")
	assert.NotContains(t, strings.ToLower(body), "reset")
}

func TestForcedPasswordReset_PasswordPolicy_Is422(t *testing.T) {
	w := httptest.NewRecorder()
	r := newJSON(t, `{"reset_token":"tok","new_password":"weak"}`)
	newHandlerWithAuth(t, &stubAuth{resetErr: auth.ErrPasswordPolicy}).ForcedPasswordReset(w, r)
	assertError(t, w, http.StatusUnprocessableEntity, "password_policy")
}

func TestForcedPasswordReset_UnexpectedError_NoInternalLeak(t *testing.T) {
	w := httptest.NewRecorder()
	r := newJSON(t, `{"reset_token":"tok","new_password":"x"}`)
	newHandlerWithAuth(t, &stubAuth{resetErr: errSentinel}).ForcedPasswordReset(w, r)
	assertError(t, w, http.StatusInternalServerError, "internal_error")
	assert.NotContains(t, w.Body.String(), "connection refused")
}

// --- RefreshSession error matrix ---

func TestRefreshSession_Unauthorized_Is401(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/auth/refresh", nil)
	newHandlerWithAuth(t, &stubAuth{refreshErr: auth.ErrUnauthorized}).RefreshSession(w, r)
	assertError(t, w, http.StatusUnauthorized, "unauthorized")
}

// --- SecondFactor error matrix ---

func TestSubmitSecondFactor_InvalidCredentials_Is401(t *testing.T) {
	w := httptest.NewRecorder()
	r := newJSON(t, `{"totp_code":"000000"}`)
	newHandlerWithAuth(t, &stubAuth{secondFactorErr: auth.ErrInvalidCredentials}).SubmitSecondFactor(w, r)
	assertError(t, w, http.StatusUnauthorized, "invalid_credentials")
}

// --- helpers ---

func newJSON(t *testing.T, body string) *http.Request {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func assertError(t *testing.T, w *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	assert.Equal(t, wantStatus, w.Code)
	var resp api.Error
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, wantCode, resp.Error.Code)
	// SECURITY INVARIANT: message must be a fixed string, not err.Error().
	// Verify the message field is non-empty and does NOT contain the sentinel internal detail.
	assert.NotEmpty(t, resp.Error.Message)
	assert.NotContains(t, resp.Error.Message, "connection refused")
	assert.NotContains(t, resp.Error.Message, "port 5432")
}
