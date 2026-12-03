package httpapi

import (
	"errors"
	"net/http"

	"github.com/3a9f6a8896/kcaddy2/app/port"
)

// authErrToHTTP maps a port auth error to a fixed (status, code, message) tuple.
// SECURITY: tuples are hard-coded constants — err.Error() is NEVER serialized.
// Unknown errors become 500/internal_error to prevent information leakage.
// ErrInvalidResetToken → 401/invalid_credentials (anti-enumeration, R7).
func authErrToHTTP(err error) (status int, code, msg string) {
	switch {
	case errors.Is(err, port.ErrAccountLocked):
		return http.StatusLocked, "account_locked", "Account is locked"
	case errors.Is(err, port.ErrInvalidCredentials):
		return http.StatusUnauthorized, "invalid_credentials", "Invalid credentials"
	case errors.Is(err, port.ErrInvalidResetToken):
		return http.StatusUnauthorized, "invalid_credentials", "Invalid credentials"
	case errors.Is(err, port.ErrPasswordPolicy):
		return http.StatusUnprocessableEntity, "password_policy", "Password does not meet policy"
	case errors.Is(err, port.ErrUnauthorized):
		return http.StatusUnauthorized, "unauthorized", "Authentication required"
	default:
		return http.StatusInternalServerError, "internal_error", "Unexpected error"
	}
}
