package audit

import "context"

// Taxonomy v1 type constants.
const (
	TypeAuthLoginSuccess            = "auth.login.success"
	TypeAuthLoginFailed             = "auth.login.failed"
	TypeAuthLogout                  = "auth.logout"
	TypeAuthSecondFactorOK          = "auth.second_factor.success"
	TypeAuthSecondFactorFail        = "auth.second_factor.failed"
	TypeAuthSessionRevoked          = "auth.session.revoked"
	TypeProfileUpdate               = "profile.update"
	TypeProfilePasswordChange       = "profile.password.change"
	TypeAdminUserCreate             = "admin.user.create"
	TypeAdminUserDelete             = "admin.user.delete"
	TypeAdminUserPasswordSet        = "admin.user.password.set"
	TypeAdminConfigSave             = "admin.config.save"
	TypeAdminConfigReload           = "admin.config.reload"
	TypeAdminSecretSet              = "admin.secret.set"
	TypeAdminSecretRotate           = "admin.secret.rotate"
	TypeAdminEngagementCreate       = "admin.engagement.create"
	TypeAdminEngagementDelete       = "admin.engagement.delete"
	TypeAdminEngagementMemberAssign = "admin.engagement.member.assign"
	TypeAdminEngagementMemberRemove = "admin.engagement.member.remove"
	TypeSystemBackupExport          = "system.backup.export"
	TypeSystemBackupImport          = "system.backup.import"
)

// Taxonomy v2 type constants.
const (
	TypeAuth2FADeviceEnroll       = "auth.2fa.device.enroll"
	TypeAuth2FADeviceDelete       = "auth.2fa.device.delete"
	TypeAuthPasswordResetRequest  = "auth.password_reset.request"
	TypeAuthPasswordResetComplete = "auth.password_reset.complete"
	TypeAdminUsersUpdate          = "admin.users.update"
	TypeAdminUsersLock            = "admin.users.lock"
	TypeAdminUsersUnlock          = "admin.users.unlock"
	TypeAdminUsersRoleAssign      = "admin.users.role.assign"
	TypeAdminUsersRoleRemove      = "admin.users.role.remove"
	TypeAdminEngagementUpdate     = "admin.engagement.update"
	TypeAdminWebhookCreate        = "admin.webhook.create"
	TypeAdminWebhookUpdate        = "admin.webhook.update"
	TypeAdminWebhookDelete        = "admin.webhook.delete"
	TypeAdminSendingProfileCreate = "admin.sending_profile.create"
	TypeAdminSendingProfileUpdate = "admin.sending_profile.update"
	TypeAdminSendingProfileDelete = "admin.sending_profile.delete"
)

func record(ctx context.Context, category, typ, severity string, target *string, auth bool, payload map[string]any) {
	Record(ctx, Entry{
		Category:      category,
		Type:          typ,
		Severity:      severity,
		Target:        target,
		Authenticated: auth,
		Payload:       payload,
	})
}

func AuthLoginSuccess(ctx context.Context, alias, sessionID string) {
	payload := map[string]any{"alias": alias}
	if sessionID != "" {
		payload["session_id"] = sessionID
	}
	record(ctx, "auth", TypeAuthLoginSuccess, "info", &alias, true, payload)
}

func AuthLoginFailed(ctx context.Context) {
	record(ctx, "auth", TypeAuthLoginFailed, "warn", nil, false, nil)
}

func AuthLogout(ctx context.Context, alias, sessionID string) {
	payload := map[string]any{"alias": alias}
	if sessionID != "" {
		payload["session_id"] = sessionID
	}
	record(ctx, "auth", TypeAuthLogout, "info", &alias, true, payload)
}

func AuthSecondFactorOK(ctx context.Context, alias string) {
	record(ctx, "auth", TypeAuthSecondFactorOK, "info", &alias, true, nil)
}

func AuthSecondFactorFail(ctx context.Context) {
	record(ctx, "auth", TypeAuthSecondFactorFail, "warn", nil, false, nil)
}

func AuthSessionRevoked(ctx context.Context, target string) {
	record(ctx, "auth", TypeAuthSessionRevoked, "info", &target, true, nil)
}

func Auth2FADeviceEnroll(ctx context.Context, kind, label string) {
	record(ctx, "auth", TypeAuth2FADeviceEnroll, "info", nil, true, map[string]any{"kind": kind, "label": label})
}

func Auth2FADeviceDelete(ctx context.Context, deviceID, kind string) {
	record(ctx, "auth", TypeAuth2FADeviceDelete, "info", &deviceID, true, map[string]any{"device_id": deviceID, "kind": kind})
}

func AuthPasswordResetRequest(ctx context.Context, targetAlias string) {
	record(ctx, "auth", TypeAuthPasswordResetRequest, "info", &targetAlias, false, map[string]any{"target_alias": targetAlias})
}

func AuthPasswordResetComplete(ctx context.Context, targetAlias string) {
	record(ctx, "auth", TypeAuthPasswordResetComplete, "info", &targetAlias, false, map[string]any{"target_alias": targetAlias})
}

func ProfileUpdate(ctx context.Context, userID string, changedFields []string) {
	payload := map[string]any{}
	if len(changedFields) > 0 {
		payload["changed_fields"] = changedFields
	}
	record(ctx, "profile", TypeProfileUpdate, "info", &userID, true, payload)
}

func ProfilePasswordChange(ctx context.Context, userID string) {
	record(ctx, "profile", TypeProfilePasswordChange, "info", &userID, true, nil)
}

func AdminUserCreate(ctx context.Context, alias, email string, isAdmin bool) {
	payload := map[string]any{"alias": alias, "is_admin": isAdmin}
	if email != "" {
		payload["email"] = email
	}
	record(ctx, "admin.users", TypeAdminUserCreate, "info", &alias, true, payload)
}

func AdminUserDelete(ctx context.Context, id, alias string) {
	payload := map[string]any{"user_id": id}
	if alias != "" {
		payload["alias"] = alias
	}
	record(ctx, "admin.users", TypeAdminUserDelete, "info", &id, true, payload)
}

func AdminUserPasswordSet(ctx context.Context, id, alias string) {
	payload := map[string]any{"user_id": id}
	if alias != "" {
		payload["alias"] = alias
	}
	record(ctx, "admin.users", TypeAdminUserPasswordSet, "info", &id, true, payload)
}

func AdminUsersUpdate(ctx context.Context, userID, alias string) {
	record(ctx, "admin.users", TypeAdminUsersUpdate, "info", &userID, true, map[string]any{"user_id": userID, "alias": alias})
}

func AdminUsersLock(ctx context.Context, userID, alias string) {
	record(ctx, "admin.users", TypeAdminUsersLock, "info", &userID, true, map[string]any{"user_id": userID, "alias": alias})
}

func AdminUsersUnlock(ctx context.Context, userID, alias string) {
	record(ctx, "admin.users", TypeAdminUsersUnlock, "info", &userID, true, map[string]any{"user_id": userID, "alias": alias})
}

func AdminUsersRoleAssign(ctx context.Context, userID, alias, roleID string) {
	record(ctx, "admin.users", TypeAdminUsersRoleAssign, "info", &userID, true, map[string]any{"user_id": userID, "alias": alias, "role_id": roleID})
}

func AdminUsersRoleRemove(ctx context.Context, userID, alias, roleID string) {
	record(ctx, "admin.users", TypeAdminUsersRoleRemove, "info", &userID, true, map[string]any{"user_id": userID, "alias": alias, "role_id": roleID})
}

func AdminConfigSave(ctx context.Context, path string) {
	payload := map[string]any{}
	if path != "" {
		payload["path"] = path
	}
	record(ctx, "admin.settings", TypeAdminConfigSave, "info", nil, true, payload)
}

func AdminConfigReload(ctx context.Context, path string) {
	payload := map[string]any{}
	if path != "" {
		payload["path"] = path
	}
	record(ctx, "admin.settings", TypeAdminConfigReload, "info", nil, true, payload)
}

func AdminSecretSet(ctx context.Context, key string) {
	record(ctx, "admin.settings", TypeAdminSecretSet, "info", &key, true, map[string]any{"key": key})
}

func AdminSecretRotate(ctx context.Context, key string) {
	record(ctx, "admin.settings", TypeAdminSecretRotate, "info", &key, true, map[string]any{"key": key})
}

func AdminWebhookCreate(ctx context.Context, eventCategory, targetURL string) {
	record(ctx, "admin.settings", TypeAdminWebhookCreate, "info", nil, true, map[string]any{"event_category": eventCategory, "target_url": targetURL})
}

func AdminWebhookUpdate(ctx context.Context, webhookID, eventCategory, targetURL string, active bool) {
	record(ctx, "admin.settings", TypeAdminWebhookUpdate, "info", &webhookID, true, map[string]any{
		"webhook_id":     webhookID,
		"event_category": eventCategory,
		"target_url":     targetURL,
		"active":         active,
	})
}

func AdminWebhookDelete(ctx context.Context, webhookID string) {
	record(ctx, "admin.settings", TypeAdminWebhookDelete, "info", &webhookID, true, map[string]any{"webhook_id": webhookID})
}

func AdminSendingProfileCreate(ctx context.Context, name, fromAddress string) {
	record(ctx, "admin.settings", TypeAdminSendingProfileCreate, "info", nil, true, map[string]any{"name": name, "from_address": fromAddress})
}

func AdminSendingProfileUpdate(ctx context.Context, profileID, name string) {
	record(ctx, "admin.settings", TypeAdminSendingProfileUpdate, "info", &profileID, true, map[string]any{"profile_id": profileID, "name": name})
}

func AdminSendingProfileDelete(ctx context.Context, profileID string) {
	record(ctx, "admin.settings", TypeAdminSendingProfileDelete, "info", &profileID, true, map[string]any{"profile_id": profileID})
}

func AdminEngagementCreate(ctx context.Context, id, name, alias string) {
	record(ctx, "admin.engagement", TypeAdminEngagementCreate, "info", &id, true, map[string]any{"engagement_id": id, "name": name, "alias": alias})
}

func AdminEngagementUpdate(ctx context.Context, engagementID string) {
	record(ctx, "admin.engagement", TypeAdminEngagementUpdate, "info", &engagementID, true, map[string]any{"engagement_id": engagementID})
}

func AdminEngagementDelete(ctx context.Context, id, name string) {
	payload := map[string]any{"engagement_id": id}
	if name != "" {
		payload["name"] = name
	}
	record(ctx, "admin.engagement", TypeAdminEngagementDelete, "info", &id, true, payload)
}

func AdminEngagementMemberAssign(ctx context.Context, engagementID, userID, role string) {
	record(ctx, "admin.engagement", TypeAdminEngagementMemberAssign, "info", &engagementID, true, map[string]any{
		"engagement_id": engagementID,
		"user_id":       userID,
		"role":          role,
	})
}

func AdminEngagementMemberRemove(ctx context.Context, engagementID, userID string) {
	record(ctx, "admin.engagement", TypeAdminEngagementMemberRemove, "info", &engagementID, true, map[string]any{
		"engagement_id": engagementID,
		"user_id":       userID,
	})
}

func SystemBackupExport(ctx context.Context, scope string) {
	record(ctx, "system", TypeSystemBackupExport, "info", &scope, true, map[string]any{"scope": scope})
}

func SystemBackupImport(ctx context.Context, scope string) {
	record(ctx, "system", TypeSystemBackupImport, "info", &scope, true, map[string]any{"scope": scope})
}
