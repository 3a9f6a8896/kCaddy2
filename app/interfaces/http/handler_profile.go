package httpapi

import (
	"errors"
	"net/http"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/services/auth"
	profilesvc "github.com/3a9f6a8896/kcaddy2/app/services/profile"
)

func (h *APIHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.profile.GetProfile(session.Username, session.ProfileID, session.IsAdmin))
}

func (h *APIHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	var body api.ProfileUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	updated := h.profile.UpdateProfile(session.Username, session.ProfileID, session.IsAdmin, body)
	writeAPIJSON(w, http.StatusOK, updated)
}

func (h *APIHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	var body api.ChangePasswordRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}

	result, err := h.profile.ChangePassword(session.Username, session.Token, body)
	switch {
	case errors.Is(err, profilesvc.ErrInvalidCurrentPassword):
		writeAPIError(w, http.StatusUnauthorized, "invalid_credentials", "Invalid credentials")
	case errors.Is(err, profilesvc.ErrPasswordPolicy):
		writeAPIError(w, http.StatusUnprocessableEntity, "password_policy", "Password does not meet policy")
	case errors.Is(err, profilesvc.ErrPasswordFrozen):
		writeAPIError(w, http.StatusConflict, "password_frozen_old_policy", "Password frozen due to old policy")
	case err != nil:
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
	default:
		// password update is unified via profile.ChangePassword (both memory and DB modes
		// update the auth store — DB mode writes to the same users row; memory mode uses the
		// in-memory map in profile.Service only, so auth.UpdatePassword still needed in that case).
		if err := h.auth.UpdatePassword(session.Username, body.NewPassword); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
			return
		}
		writeAPIJSON(w, http.StatusOK, result)
	}
}

func (h *APIHandler) EnrollTotp(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.profile.EnrollTotp(session.Username))
}

func (h *APIHandler) ConfirmTotp(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	var body api.TotpConfirmRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	device, err := h.profile.ConfirmTotp(session.Username, body)
	if errors.Is(err, profilesvc.ErrInvalidTotpCode) {
		writeAPIError(w, http.StatusUnprocessableEntity, "invalid_totp_code", "Invalid authenticator code")
		return
	}
	if errors.Is(err, profilesvc.ErrEnrollmentNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Enrollment not found or expired — restart setup")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, device)
}

func (h *APIHandler) BeginPasskeyRegistration(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.profile.BeginPasskeyRegistration(session.Username))
}

func (h *APIHandler) FinishPasskeyRegistration(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	var body api.PasskeyRegistrationResult
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	device, err := h.profile.FinishPasskeyRegistration(session.Username, body)
	switch {
	case errors.Is(err, auth.ErrCeremonyExpired):
		writeAPIError(w, http.StatusGone, "ceremony_expired", "Passkey session expired — restart from step 1")
		return
	case err != nil:
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, device)
}

func (h *APIHandler) ListProfileTwoFactorDevices(w http.ResponseWriter, r *http.Request, _ api.ListProfileTwoFactorDevicesParams) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.profile.ListTwoFactorDevices(session.Username))
}

func (h *APIHandler) DeleteProfileTwoFactorDevice(w http.ResponseWriter, r *http.Request, deviceId api.DeviceId) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := h.profile.DeleteTwoFactorDevice(session.Username, deviceId); errors.Is(err, profilesvc.ErrDeviceNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Two-factor device not found")
		return
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) ListProfileSessions(w http.ResponseWriter, r *http.Request, _ api.ListProfileSessionsParams) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.profile.ListSessions(session.Username, session.Token))
}

func (h *APIHandler) RevokeProfileSessions(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	var body api.BulkSessionRevokeRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	result := h.profile.RevokeSessions(session.Username, session.Token, body.Scope)
	writeAPIJSON(w, http.StatusOK, result)
}

func (h *APIHandler) RevokeProfileSession(w http.ResponseWriter, r *http.Request, sessionId api.SessionId) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := h.profile.RevokeSession(session.Username, session.Token, sessionId); errors.Is(err, profilesvc.ErrSessionNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Session not found")
		return
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) ListProfileEngagements(w http.ResponseWriter, r *http.Request, _ api.ListProfileEngagementsParams) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.profile.ListEngagements(session.Username))
}
