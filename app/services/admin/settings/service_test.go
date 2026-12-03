package settings_test

import (
	"context"
	"testing"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/admin/settings"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Characterization tests — lock current memory-mode behaviour before structural moves.
// Do not assert implementation details; assert observable output shapes.

func newSvc() *settings.Service { return settings.NewService() }

var bg = context.Background()

func TestGetConfig_ReturnsDocument(t *testing.T) {
	svc := newSvc()
	cfg := svc.GetConfig(bg)
	assert.NotEmpty(t, cfg.Content)
	assert.NotNil(t, cfg.UpdatedAt)
	assert.NotNil(t, cfg.Version)
}

func TestUpdateConfig_ChangesContent(t *testing.T) {
	svc := newSvc()
	before := svc.GetConfig(bg)
	updated := svc.UpdateConfig(bg, api.ConfigUpdate{Content: "# new\napp:\n  name: test\n"})
	assert.Equal(t, "# new\napp:\n  name: test\n", updated.Content)
	assert.NotEqual(t, before.Version, updated.Version)
}

func TestValidateConfig_InvalidKeyword(t *testing.T) {
	svc := newSvc()
	result := svc.ValidateConfig(api.ConfigUpdate{Content: "invalid yaml"})
	assert.False(t, result.Valid)
	require.NotNil(t, result.Errors)
	assert.Len(t, *result.Errors, 1)
}

func TestValidateConfig_ValidContent(t *testing.T) {
	svc := newSvc()
	validYAML := "auth_mode: team\nserver:\n  host: 127.0.0.1\n  port: 8080\nlog:\n  level: info\nobservability:\n  metrics:\n    enabled: true\n    path: /metrics\n"
	result := svc.ValidateConfig(api.ConfigUpdate{Content: validYAML})
	assert.True(t, result.Valid)
}

func TestListSecrets_ReturnsDefaults(t *testing.T) {
	svc := newSvc()
	list := svc.ListSecrets(bg)
	assert.GreaterOrEqual(t, len(list.Data), 1)
}

func TestGetSecretStatus_KnownKey(t *testing.T) {
	svc := newSvc()
	status, err := svc.GetSecretStatus(bg, "JWT_SECRET")
	require.NoError(t, err)
	assert.Equal(t, "JWT_SECRET", status.Key)
}

func TestGetSecretStatus_UnknownKey_Error(t *testing.T) {
	svc := newSvc()
	_, err := svc.GetSecretStatus(bg, "NONEXISTENT_KEY")
	assert.ErrorIs(t, err, settings.ErrSecretNotFound)
}

func TestSetSecret_UpdatesStatus(t *testing.T) {
	svc := newSvc()
	status := svc.SetSecret(bg, "DB_PASSWORD", api.SecretSetRequest{Value: "s3cr3t"})
	assert.True(t, status.IsSet)
	assert.Equal(t, "DB_PASSWORD", status.Key)
}

func TestGetServerSettings_ReturnsDefaults(t *testing.T) {
	svc := newSvc()
	srv := svc.GetServerSettings(bg)
	assert.Equal(t, int32(8080), srv.HttpPort)
}

func TestUpdateServerSettings_ChangesPort(t *testing.T) {
	svc := newSvc()
	port := int32(9090)
	updated := svc.UpdateServerSettings(bg, api.ServerSettingsUpdate{HttpPort: &port})
	assert.Equal(t, int32(9090), updated.HttpPort)
}

func TestGetSecurityPolicy_ReturnsDefaults(t *testing.T) {
	svc := newSvc()
	pol := svc.GetSecurityPolicy(bg)
	assert.Greater(t, pol.LockoutThreshold, int32(0))
}

func TestUpdateSecurityPolicy_ChangesThreshold(t *testing.T) {
	svc := newSvc()
	threshold := int32(10)
	updated := svc.UpdateSecurityPolicy(bg, api.SecurityPolicyUpdate{LockoutThreshold: &threshold})
	assert.Equal(t, int32(10), updated.LockoutThreshold)
}

func TestListSendingProfiles_HasSeed(t *testing.T) {
	svc := newSvc()
	list := svc.ListSendingProfiles(bg)
	assert.Len(t, list.Data, 1, "seed profile expected")
	assert.Equal(t, "Default SMTP", list.Data[0].Name)
}

func TestCreateAndGetSendingProfile(t *testing.T) {
	svc := newSvc()
	email := openapi_types.Email("test@example.com")
	created := svc.CreateSendingProfile(bg, api.SendingProfileCreate{Name: "Test", FromAddress: email})
	got, err := svc.GetSendingProfile(bg, created.Id)
	require.NoError(t, err)
	assert.Equal(t, "Test", got.Name)
}

func TestDeleteSendingProfile_NotFound(t *testing.T) {
	svc := newSvc()
	err := svc.DeleteSendingProfile(bg, [16]byte{})
	assert.ErrorIs(t, err, settings.ErrSendingProfileNotFound)
}

func TestReloadConfig_MemoryMode_Error(t *testing.T) {
	svc := newSvc()
	_, err := svc.ReloadConfig()
	assert.ErrorIs(t, err, settings.ErrAsyncUnavailable)
}
