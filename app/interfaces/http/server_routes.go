package httpapi

import (
	"errors"
	"net/http"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtfiles"
	"github.com/go-chi/chi/v5"
)

func newWrapper(h api.ServerInterface) *api.ServerInterfaceWrapper {
	return &api.ServerInterfaceWrapper{
		Handler: h,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			var reqHeader *api.RequiredHeaderError
			if errors.As(err, &reqHeader) && reqHeader.ParamName == mgmtfiles.MgmtActionHeader {
				writeAPIError(w, http.StatusForbidden, "forbidden", "CSRF header required")
				return
			}
			http.Error(w, err.Error(), http.StatusBadRequest)
		},
	}
}

func registerAuthRoutes(r chi.Router, w *api.ServerInterfaceWrapper) {
	r.Post("/auth/forced-password-reset", w.ForcedPasswordReset)
	r.Get("/auth/keys", w.ListApiKeys)
	r.Post("/auth/keys", w.CreateApiKey)
	r.Delete("/auth/keys/{keyId}", w.RevokeApiKey)
	r.Post("/auth/login", w.Login)
	r.Post("/auth/logout", w.Logout)
	r.Post("/auth/refresh", w.RefreshSession)
	r.Post("/auth/second-factor", w.SubmitSecondFactor)
	// /auth/token and /auth/token/refresh are registered with rate-limiting in buildRouter.
	r.Get("/me", w.GetMe)
}

// registerAuthRoutesSolo exposes password/session auth only — no TOTP second-factor
// route. WebAuthn lives under profile routes, also omitted in solo mode.
func registerAuthRoutesSolo(r chi.Router, w *api.ServerInterfaceWrapper) {
	r.Post("/auth/forced-password-reset", w.ForcedPasswordReset)
	r.Get("/auth/keys", w.ListApiKeys)
	r.Post("/auth/keys", w.CreateApiKey)
	r.Delete("/auth/keys/{keyId}", w.RevokeApiKey)
	r.Post("/auth/login", w.Login)
	r.Post("/auth/logout", w.Logout)
	r.Post("/auth/refresh", w.RefreshSession)
	r.Get("/me", w.GetMe)
}

func registerAdminRoutes(r chi.Router, w *api.ServerInterfaceWrapper) {
	r.Post("/admin/backup/export", w.ExportFullBackup)
	r.Post("/admin/backup/import", w.ImportFullBackup)
	r.Post("/admin/backup/{entity}/export", w.ExportEntityBackup)
	r.Post("/admin/backup/{entity}/import", w.ImportEntityBackup)

	r.Delete("/admin/engagements", w.DeleteEngagements)
	r.Get("/admin/engagements", w.ListEngagements)
	r.Post("/admin/engagements", w.CreateEngagement)
	r.Delete("/admin/engagements/{engagementId}", w.DeleteEngagement)
	r.Get("/admin/engagements/{engagementId}", w.GetEngagement)
	r.Patch("/admin/engagements/{engagementId}", w.UpdateEngagement)
	r.Get("/admin/engagements/{engagementId}/members", w.ListEngagementMembers)
	r.Post("/admin/engagements/{engagementId}/members", w.AssignEngagementMember)
	r.Delete("/admin/engagements/{engagementId}/members/{userId}", w.RemoveEngagementMember)

	r.Get("/admin/logs/badge-counts", w.GetBadgeCounts)
	r.Post("/admin/logs/badge-counts/mark-seen", w.MarkTabSeen)
	r.Delete("/admin/logs/events", w.DeleteEvents)
	r.Get("/admin/logs/events", w.ListEvents)
	r.Delete("/admin/logs/events/{eventId}", w.DeleteEvent)
	r.Get("/admin/logs/events/{eventId}", w.GetEvent)
	r.Post("/admin/logs/health/checks", w.RunHealthCheck)
	r.Get("/admin/logs/webhooks", w.ListWebhooks)
	r.Post("/admin/logs/webhooks", w.CreateWebhook)
	r.Delete("/admin/logs/webhooks/{webhookId}", w.DeleteWebhook)
	r.Get("/admin/logs/webhooks/{webhookId}", w.GetWebhook)
	r.Patch("/admin/logs/webhooks/{webhookId}", w.UpdateWebhook)
	r.Post("/admin/logs/webhooks/{webhookId}/test", w.TestWebhook)
	r.Delete("/admin/logs/weblogs", w.DeleteWeblogs)
	r.Get("/admin/logs/weblogs", w.ListWeblogs)
	r.Delete("/admin/logs/weblogs/{weblogId}", w.DeleteWeblog)
	r.Get("/admin/logs/weblogs/{weblogId}", w.GetWeblog)

	r.Get("/admin/roles", w.ListRoles)
	r.Get("/admin/roles/{roleId}/users", w.ListRoleUsers)
	r.Post("/admin/roles/{roleId}/users", w.AssignUsersToRole)

	r.Get("/admin/settings/config", w.GetConfig)
	r.Put("/admin/settings/config", w.UpdateConfig)
	r.Post("/admin/settings/config/reload", w.ReloadConfig)
	r.Post("/admin/settings/config/validate", w.ValidateConfig)
	r.Get("/admin/settings/secrets", w.ListSecrets)
	r.Get("/admin/settings/secrets/{secretKey}", w.GetSecretStatus)
	r.Put("/admin/settings/secrets/{secretKey}", w.SetSecret)
	r.Post("/admin/settings/secrets/{secretKey}/rotate", w.RotateSecret)
	r.Get("/admin/settings/security", w.GetSecurityPolicy)
	r.Put("/admin/settings/security", w.UpdateSecurityPolicy)
	r.Get("/admin/settings/sending-profiles", w.ListSendingProfiles)
	r.Post("/admin/settings/sending-profiles", w.CreateSendingProfile)
	r.Delete("/admin/settings/sending-profiles/{profileId}", w.DeleteSendingProfile)
	r.Get("/admin/settings/sending-profiles/{profileId}", w.GetSendingProfile)
	r.Patch("/admin/settings/sending-profiles/{profileId}", w.UpdateSendingProfile)
	r.Get("/admin/settings/server", w.GetServerSettings)
	r.Put("/admin/settings/server", w.UpdateServerSettings)
	r.Post("/admin/settings/server/certificate", w.UploadServerCertificate)

	r.Delete("/admin/users", w.DeleteUsers)
	r.Get("/admin/users", w.ListUsers)
	r.Post("/admin/users", w.CreateUser)
	r.Delete("/admin/users/{userId}", w.DeleteUser)
	r.Get("/admin/users/{userId}", w.GetUser)
	r.Patch("/admin/users/{userId}", w.UpdateUser)
	r.Put("/admin/users/{userId}/password", w.SetUserPassword)
	r.Delete("/admin/users/{userId}/sessions", w.RevokeUserSessions)
	r.Get("/admin/users/{userId}/sessions", w.ListUserSessions)
	r.Delete("/admin/users/{userId}/sessions/{sessionId}", w.RevokeUserSession)
	r.Get("/admin/users/{userId}/two-factor-devices", w.ListUserTwoFactorDevices)
	r.Delete("/admin/users/{userId}/two-factor-devices/{deviceId}", w.DeleteUserTwoFactorDevice)
}

func registerProfileRoutes(r chi.Router, w *api.ServerInterfaceWrapper) {
	r.Get("/profile", w.GetProfile)
	r.Patch("/profile", w.UpdateProfile)
	r.Get("/profile/engagements", w.ListProfileEngagements)
	r.Post("/profile/passkeys/register/begin", w.BeginPasskeyRegistration)
	r.Post("/profile/passkeys/register/finish", w.FinishPasskeyRegistration)
	r.Put("/profile/password", w.ChangePassword)
	r.Delete("/profile/sessions", w.RevokeProfileSessions)
	r.Get("/profile/sessions", w.ListProfileSessions)
	r.Delete("/profile/sessions/{sessionId}", w.RevokeProfileSession)
	r.Post("/profile/totp/confirm", w.ConfirmTotp)
	r.Post("/profile/totp/enroll", w.EnrollTotp)
	r.Get("/profile/two-factor-devices", w.ListProfileTwoFactorDevices)
	r.Delete("/profile/two-factor-devices/{deviceId}", w.DeleteProfileTwoFactorDevice)
}

// registerProfileRoutesSolo omits WebAuthn/TOTP enrollment routes.
func registerProfileRoutesSolo(r chi.Router, w *api.ServerInterfaceWrapper) {
	r.Get("/profile", w.GetProfile)
	r.Patch("/profile", w.UpdateProfile)
	r.Get("/profile/engagements", w.ListProfileEngagements)
	r.Put("/profile/password", w.ChangePassword)
	r.Delete("/profile/sessions", w.RevokeProfileSessions)
	r.Get("/profile/sessions", w.ListProfileSessions)
	r.Delete("/profile/sessions/{sessionId}", w.RevokeProfileSession)
}

func registerPortalRoutes(r chi.Router, w *api.ServerInterfaceWrapper) {
	r.Get("/portal/events", w.ListPortalEvents)
	r.Get("/portal/weblogs", w.ListPortalWeblogs)
}
