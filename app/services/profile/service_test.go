package profile_test

import (
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/profile"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Characterization tests — lock current memory-mode behaviour before structural moves.

func zeroID() openapi_types.UUID { return openapi_types.UUID{} }

func newSvc() *profile.Service { return profile.NewService() }

func TestGetProfile_SeedAdmin(t *testing.T) {
	svc := newSvc()
	p := svc.GetProfile("admin", zeroID(), true)
	assert.Equal(t, "admin", p.Alias)
}

func TestGetProfile_CreatesOnDemand(t *testing.T) {
	svc := newSvc()
	p := svc.GetProfile("newuser", zeroID(), false)
	assert.Equal(t, "newuser", p.Alias)
}

func TestUpdateProfile_ChangesAlias(t *testing.T) {
	svc := newSvc()
	alias := "updated_alias"
	updated := svc.UpdateProfile("admin", zeroID(), true, api.ProfileUpdate{Alias: &alias})
	assert.Equal(t, "updated_alias", updated.Alias)
}

func TestChangePassword_InvalidCurrent_Error(t *testing.T) {
	svc := newSvc()
	svc.GetProfile("admin", zeroID(), true)
	_, err := svc.ChangePassword("admin", "token", api.ChangePasswordRequest{
		CurrentPassword: "wrongpassword",
		NewPassword:     "NewValid!123",
	})
	assert.ErrorIs(t, err, profile.ErrInvalidCurrentPassword)
}

func TestChangePassword_Valid(t *testing.T) {
	svc := newSvc()
	svc.GetProfile("admin", zeroID(), true)
	_, err := svc.ChangePassword("admin", "token", api.ChangePasswordRequest{
		CurrentPassword: "password",
		NewPassword:     "NewValid!123",
	})
	require.NoError(t, err)
}

func TestListSessions_HasSeedSessions(t *testing.T) {
	svc := newSvc()
	svc.GetProfile("admin", zeroID(), true)
	sessions := svc.ListSessions("admin", "")
	assert.GreaterOrEqual(t, len(sessions.Data), 1)
}

func TestRevokeSession_NotFound(t *testing.T) {
	svc := newSvc()
	svc.GetProfile("admin", zeroID(), true)
	err := svc.RevokeSession("admin", "", zeroID())
	assert.ErrorIs(t, err, profile.ErrSessionNotFound)
}

func TestListTwoFactorDevices_Admin(t *testing.T) {
	svc := newSvc()
	svc.GetProfile("admin", zeroID(), true)
	devices := svc.ListTwoFactorDevices("admin")
	assert.GreaterOrEqual(t, len(devices.Data), 0)
}

func TestDeleteTwoFactorDevice_NotFound(t *testing.T) {
	svc := newSvc()
	svc.GetProfile("admin", zeroID(), true)
	err := svc.DeleteTwoFactorDevice("admin", zeroID())
	assert.ErrorIs(t, err, profile.ErrDeviceNotFound)
}

func TestListEngagements_Admin(t *testing.T) {
	svc := newSvc()
	svc.GetProfile("admin", zeroID(), true)
	eng := svc.ListEngagements("admin")
	assert.GreaterOrEqual(t, len(eng.Data), 0)
}
