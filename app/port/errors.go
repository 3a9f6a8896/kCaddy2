package port

import "errors"

// Transport-neutral error sentinels returned by port implementations.
// HTTP adapters map these via authErrToHTTP; NEVER serialize err.Error().
var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrAccountLocked      = errors.New("account locked")
	ErrUnauthorized       = errors.New("unauthorized")
	// ErrInvalidResetToken maps to 401/invalid_credentials (anti-enumeration, R7).
	ErrInvalidResetToken = errors.New("invalid reset token")
	ErrPasswordPolicy    = errors.New("password policy")
	// ErrNotFound: resource absent or caller does not own it (anti-enumeration).
	ErrNotFound = errors.New("not found")
	// ErrTokenReplayed: client refresh token already rotated; entire family revoked.
	ErrTokenReplayed = errors.New("token replayed")
)
