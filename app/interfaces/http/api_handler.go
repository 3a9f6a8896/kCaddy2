package httpapi

import (
	"net/http"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	adminengagement "github.com/3a9f6a8896/kcaddy2/app/services/admin/engagement"
	adminlogs "github.com/3a9f6a8896/kcaddy2/app/services/admin/logs"
	adminsettings "github.com/3a9f6a8896/kcaddy2/app/services/admin/settings"
	adminusers "github.com/3a9f6a8896/kcaddy2/app/services/admin/users"
	"github.com/3a9f6a8896/kcaddy2/app/services/globallogger"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtdashboard"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtfiles"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtscenario"
	"github.com/3a9f6a8896/kcaddy2/app/services/mgmtsignatures"
	"github.com/3a9f6a8896/kcaddy2/app/services/profile"
)

// APIHandler implements generated OpenAPI P0 routes.
type APIHandler struct {
	api.Unimplemented

	cfg             *config.Config
	auth            port.Auth
	apiKeys         port.APIKeys
	profile         *profile.Service
	adminSettings   *adminsettings.Service
	adminUsers      *adminusers.Service
	adminEngagement *adminengagement.Service
	adminLogs       *adminlogs.Service
	globalLogger    *globallogger.Service
	mgmtFiles       *mgmtfiles.Service
	dashboard       *mgmtdashboard.Service
	scenarios       *mgmtscenario.Service
	signatures      *mgmtsignatures.Service
}

// NewAPIHandler constructs the contract-first HTTP handler surface.
func NewAPIHandler(
	authSvc port.Auth,
	apiKeysSvc port.APIKeys,
	profileSvc *profile.Service,
	adminSettingsSvc *adminsettings.Service,
	adminUsersSvc *adminusers.Service,
	adminEngagementSvc *adminengagement.Service,
	adminLogsSvc *adminlogs.Service,
) *APIHandler {
	return &APIHandler{
		auth:            authSvc,
		apiKeys:         apiKeysSvc,
		profile:         profileSvc,
		adminSettings:   adminSettingsSvc,
		adminUsers:      adminUsersSvc,
		adminEngagement: adminEngagementSvc,
		adminLogs:       adminLogsSvc,
		globalLogger:    newGlobalLoggerService(),
	}
}

// WithConfig attaches runtime config (bind gate for live mgmt logs).
func (h *APIHandler) WithConfig(cfg *config.Config) *APIHandler {
	if h != nil {
		h.cfg = cfg
	}
	return h
}

// WithGlobalLogger injects a Global Logger service (tests).
func (h *APIHandler) WithGlobalLogger(svc *globallogger.Service) *APIHandler {
	if h != nil {
		h.globalLogger = svc
	}
	return h
}

// WithMgmtFiles injects the mgmt file explorer service (tests).
func (h *APIHandler) WithMgmtFiles(svc *mgmtfiles.Service) *APIHandler {
	if h != nil {
		h.mgmtFiles = svc
	}
	return h
}

// WithDashboard injects the dashboard stats aggregator (tests / wiring).
func (h *APIHandler) WithDashboard(svc *mgmtdashboard.Service) *APIHandler {
	if h != nil {
		h.dashboard = svc
	}
	return h
}

// WithScenarios injects the live-scenario projector (tests / wiring).
func (h *APIHandler) WithScenarios(svc *mgmtscenario.Service) *APIHandler {
	if h != nil {
		h.scenarios = svc
	}
	return h
}

// WithSignatures injects the signatures catalog service (tests / wiring).
func (h *APIHandler) WithSignatures(svc *mgmtsignatures.Service) *APIHandler {
	if h != nil {
		h.signatures = svc
	}
	return h
}

// Login handles POST /auth/login.
func (h *APIHandler) Login(w http.ResponseWriter, r *http.Request) {
	var body api.LoginRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}

	result, fx, err := h.auth.LoginWithEffects(body)
	if err != nil {
		status, code, msg := authErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	if fx != nil && fx.RememberCookie != "" {
		setRememberMeCookie(w, fx.RememberCookie)
	}
	if result.Session != nil {
		setAccessCookie(w, result.Session.AccessToken, result.Session.ExpiresAt)
	}
	writeAPIJSON(w, http.StatusOK, result)
}

// SubmitSecondFactor handles POST /auth/second-factor.
func (h *APIHandler) SubmitSecondFactor(w http.ResponseWriter, r *http.Request) {
	var body api.SecondFactorRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}

	result, err := h.auth.SubmitSecondFactor(body)
	if err != nil {
		status, code, msg := authErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	if result.Session != nil {
		setAccessCookie(w, result.Session.AccessToken, result.Session.ExpiresAt)
	}
	writeAPIJSON(w, http.StatusOK, result)
}

// RefreshSession handles POST /auth/refresh.
func (h *APIHandler) RefreshSession(w http.ResponseWriter, r *http.Request) {
	remember := rememberMeFromRequest(r)
	session, rotated, err := h.auth.RefreshSession(remember)
	if err != nil {
		status, code, msg := authErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	if rotated != "" {
		setRememberMeCookie(w, rotated)
	}
	setAccessCookie(w, session.AccessToken, session.ExpiresAt)
	writeAPIJSON(w, http.StatusOK, session)
}

// Logout handles POST /auth/logout.
func (h *APIHandler) Logout(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	h.auth.Logout(token, rememberMeFromRequest(r))
	clearRememberMeCookie(w)
	clearAccessCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// ForcedPasswordReset handles POST /auth/forced-password-reset.
func (h *APIHandler) ForcedPasswordReset(w http.ResponseWriter, r *http.Request) {
	var body api.ForcedPasswordResetRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}

	session, err := h.auth.ForcedPasswordReset(body)
	if err != nil {
		status, code, msg := authErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	setAccessCookie(w, session.AccessToken, session.ExpiresAt)
	writeAPIJSON(w, http.StatusOK, session)
}

// GetMe handles GET /me.
func (h *APIHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token == "" {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	me, err := h.auth.Me(token)
	if err != nil {
		status, code, msg := authErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, me)
}
