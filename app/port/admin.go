package port

import (
	"context"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// AdminSettings is the settings-management port consumed by the HTTP adapter.
type AdminSettings interface {
	GetConfig(ctx context.Context) api.ConfigDocument
	UpdateConfig(ctx context.Context, update api.ConfigUpdate) api.ConfigDocument
	ValidateConfig(update api.ConfigUpdate) api.ConfigValidationResult
	ReloadConfig() (api.OperationAccepted, error)
	ListSecrets(ctx context.Context) api.SecretStatusList
	GetSecretStatus(ctx context.Context, secretKey string) (api.SecretStatus, error)
	SetSecret(ctx context.Context, secretKey string, req api.SecretSetRequest) api.SecretStatus
	RotateSecret(ctx context.Context, secretKey string) (api.OperationAccepted, error)
	GetServerSettings(ctx context.Context) api.ServerSettings
	UpdateServerSettings(ctx context.Context, update api.ServerSettingsUpdate) api.ServerSettings
	UploadServerCertificate(req api.CertificateUploadRequest) api.CertificateInfo
	GetSecurityPolicy(ctx context.Context) api.SecurityPolicy
	UpdateSecurityPolicy(ctx context.Context, update api.SecurityPolicyUpdate) api.SecurityPolicy
	ListSendingProfiles(ctx context.Context) api.SendingProfileList
	GetSendingProfile(ctx context.Context, profileID openapi_types.UUID) (api.SendingProfile, error)
	CreateSendingProfile(ctx context.Context, req api.SendingProfileCreate) api.SendingProfile
	UpdateSendingProfile(ctx context.Context, profileID openapi_types.UUID, req api.SendingProfileUpdate) (api.SendingProfile, error)
	DeleteSendingProfile(ctx context.Context, profileID openapi_types.UUID) error
}

// AdminUsers is the user-management port consumed by the HTTP adapter.
type AdminUsers interface {
	ListUsers() api.UserList
	CreateUser(req api.UserCreate) (api.User, error)
	GetUser(userID openapi_types.UUID) (api.User, error)
	UpdateUser(userID openapi_types.UUID, req api.UserUpdate) (api.User, error)
	DeleteUser(userID openapi_types.UUID) error
	DeleteUsers(req api.BulkIdRequest) api.BulkDeleteResult
	SetUserPassword(userID openapi_types.UUID, req api.AdminSetPasswordRequest) (api.PasswordChangeResult, error)
	ListUserSessions(userID openapi_types.UUID) (api.SessionList, error)
	RevokeUserSessions(userID openapi_types.UUID) (api.SessionRevokeResult, error)
	RevokeUserSession(userID, sessionID openapi_types.UUID) error
	ListUserTwoFactorDevices(userID openapi_types.UUID) (api.TwoFactorDeviceList, error)
	DeleteUserTwoFactorDevice(userID, deviceID openapi_types.UUID) error
	ListRoles() api.RoleList
	ListRoleUsers(roleID api.RoleKey) (api.UserList, error)
	AssignUsersToRole(roleID api.RoleKey, req api.RoleAssignmentRequest) (api.RoleAssignmentResult, error)
}

// AdminLogs is the observability-logs port consumed by the HTTP adapter.
type AdminLogs interface {
	RunHealthCheck(req api.HealthCheckRequest) api.HealthCheckResult
	ListWeblogs(params api.ListWeblogsParams) api.WeblogList
	GetWeblog(weblogID openapi_types.UUID) (api.Weblog, error)
	DeleteWeblog(weblogID openapi_types.UUID) error
	DeleteWeblogs(req api.BulkIdRequest) api.BulkDeleteResult
	ListEvents(params api.ListEventsParams) api.EventList
	GetEvent(eventID openapi_types.UUID) (api.Event, error)
	ListWebhooks() api.WebhookList
	CreateWebhook(ctx context.Context, req api.WebhookCreate) api.Webhook
	GetWebhook(webhookID openapi_types.UUID) (api.Webhook, error)
	UpdateWebhook(ctx context.Context, webhookID openapi_types.UUID, req api.WebhookUpdate) (api.Webhook, error)
	DeleteWebhook(ctx context.Context, webhookID openapi_types.UUID) error
	TestWebhook(webhookID openapi_types.UUID) (api.WebhookTestResult, error)
}

// AdminEngagement is the engagement-management port consumed by the HTTP adapter.
type AdminEngagement interface {
	ListEngagements() api.EngagementList
	CreateEngagement(req api.EngagementCreate) api.Engagement
	GetEngagement(engagementID openapi_types.UUID) (api.Engagement, error)
	UpdateEngagement(engagementID openapi_types.UUID, req api.EngagementUpdate) (api.Engagement, error)
	DeleteEngagement(engagementID openapi_types.UUID) error
	DeleteEngagements(req api.BulkIdRequest) api.BulkDeleteResult
	ListMembers(engagementID openapi_types.UUID) (api.EngagementMemberList, error)
	AssignMember(engagementID openapi_types.UUID, req api.EngagementMemberAssignRequest) (api.EngagementMember, error)
	RemoveMember(engagementID, userID openapi_types.UUID) error
	ExportFullBackup() api.BackupPayload
	ImportFullBackup(payload api.BackupPayload) (api.BackupImportResult, error)
	ExportEntityBackup(entity api.BackupEntity) api.BackupPayload
	ImportEntityBackup(entity api.BackupEntity) api.BackupImportResult
}
