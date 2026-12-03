// Package port defines the in-process interfaces ("ports") that the framework's
// adapters (HTTP, WS, CLI) depend on instead of concrete service implementations.
package port

import (
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Auth is the authentication port consumed by the HTTP/WS adapters.
// LoginSideEffect is defined in port/login.go (P10 — severs the port→services/auth dependency).
// Error taxonomy is defined in port/errors.go (severs the auth.Err* dependency).
// Actor is defined in port/actor.go (severs the port→services/authctx dependency).
type Auth interface {
	ResolveActor(accessToken string) (Actor, bool)
	ResolveBearer(accessToken string) (username string, isAdmin bool, profileID openapi_types.UUID, err error)
	LoginWithEffects(req api.LoginRequest) (api.LoginResult, *LoginSideEffect, error)
	SubmitSecondFactor(req api.SecondFactorRequest) (api.LoginResult, error)
	RefreshSession(rememberToken string) (api.Session, string, error)
	Logout(accessToken, rememberToken string)
	ForcedPasswordReset(req api.ForcedPasswordResetRequest) (api.Session, error)
	UpdatePassword(username, newPassword string) error
	Me(accessToken string) (api.MeResponse, error)
	// ExchangeAPIKey validates a plaintext API key and issues a client access token
	// plus an opaque refresh token for the client-credential flow.
	ExchangeAPIKey(apiKey string) (api.ClientTokenResult, error)
	// RefreshClientToken rotates a client credential refresh token.
	// Replay detection: if the presented token was already rotated, the entire
	// family is revoked and ErrTokenReplayed is returned.
	RefreshClientToken(refreshToken string) (api.ClientTokenRefreshResult, error)
}
