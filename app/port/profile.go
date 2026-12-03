package port

import (
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Profile is the user-profile port consumed by the HTTP adapter.
type Profile interface {
	GetProfile(username string, profileID openapi_types.UUID, isAdmin bool) api.Profile
	UpdateProfile(username string, profileID openapi_types.UUID, isAdmin bool, patch api.ProfileUpdate) api.Profile
	ChangePassword(username, currentAccessToken string, req api.ChangePasswordRequest) (api.PasswordChangeResult, error)
	EnrollTotp(username string) api.TotpEnrollment
	ConfirmTotp(username string, req api.TotpConfirmRequest) (api.TwoFactorDevice, error)
	BeginPasskeyRegistration(username string) api.PasskeyRegistrationOptions
	FinishPasskeyRegistration(username string, req api.PasskeyRegistrationResult) (api.TwoFactorDevice, error)
	ListTwoFactorDevices(username string) api.TwoFactorDeviceList
	DeleteTwoFactorDevice(username string, deviceID openapi_types.UUID) error
	ListSessions(username, currentAccessToken string) api.SessionList
	RevokeSessions(username, currentAccessToken string, scope api.BulkSessionRevokeRequestScope) api.SessionRevokeResult
	RevokeSession(username, currentAccessToken string, sessionID openapi_types.UUID) error
	ListEngagements(username string) api.ProfileEngagementList
}
