package httpapi_test

import (
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/authctx"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// stubAuth implements port.Auth for error-matrix tests.
// Only the methods exercised by the auth handler are populated via fields.
type stubAuth struct {
	loginErr        error
	secondFactorErr error
	refreshErr      error
	resetErr        error
	meErr           error
}

var _ port.Auth = (*stubAuth)(nil)

func (s *stubAuth) LoginWithEffects(_ api.LoginRequest) (api.LoginResult, *port.LoginSideEffect, error) {
	return api.LoginResult{}, nil, s.loginErr
}
func (s *stubAuth) SubmitSecondFactor(_ api.SecondFactorRequest) (api.LoginResult, error) {
	return api.LoginResult{}, s.secondFactorErr
}
func (s *stubAuth) RefreshSession(_ string) (api.Session, string, error) {
	return api.Session{}, "", s.refreshErr
}
func (s *stubAuth) Logout(_ string, _ string)               {}
func (s *stubAuth) UpdatePassword(_ string, _ string) error { return nil }
func (s *stubAuth) ForcedPasswordReset(_ api.ForcedPasswordResetRequest) (api.Session, error) {
	return api.Session{}, s.resetErr
}
func (s *stubAuth) Me(_ string) (api.MeResponse, error) {
	return api.MeResponse{}, s.meErr
}
func (s *stubAuth) ResolveActor(_ string) (authctx.Actor, bool) {
	return authctx.Actor{}, false
}
func (s *stubAuth) ResolveBearer(_ string) (string, bool, openapi_types.UUID, error) {
	return "", false, openapi_types.UUID{}, nil
}
func (s *stubAuth) ExchangeAPIKey(_ string) (api.ClientTokenResult, error) {
	return api.ClientTokenResult{}, nil
}
func (s *stubAuth) RefreshClientToken(_ string) (api.ClientTokenRefreshResult, error) {
	return api.ClientTokenRefreshResult{}, nil
}

// newHandlerWithAuth constructs an APIHandler wired only to the given port.Auth
// stub. Non-auth services are nil — fine for tests that only exercise auth routes.
func newHandlerWithAuth(t *testing.T, a port.Auth) *httpapi.APIHandler {
	t.Helper()
	return httpapi.NewAPIHandler(a, nil, nil, nil, nil, nil, nil)
}
