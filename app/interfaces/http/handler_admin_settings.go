package httpapi

import (
	"errors"
	"net/http"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	adminsettings "github.com/3a9f6a8896/kcaddy2/app/services/admin/settings"
)

func (h *APIHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.GetConfig(r.Context()))
}

func (h *APIHandler) UpdateConfig(w http.ResponseWriter, r *http.Request, _ api.UpdateConfigParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.ConfigUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.UpdateConfig(r.Context(), body))
}

func (h *APIHandler) ValidateConfig(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.ConfigUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	result := h.adminSettings.ValidateConfig(body)
	if !result.Valid {
		writeAPIJSON(w, http.StatusUnprocessableEntity, result)
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

func (h *APIHandler) ReloadConfig(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	result, err := h.adminSettings.ReloadConfig()
	if errors.Is(err, adminsettings.ErrAsyncUnavailable) {
		writeAPIError(w, http.StatusServiceUnavailable, "service_unavailable", "Async jobs require database")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusAccepted, result)
}

func (h *APIHandler) ListSecrets(w http.ResponseWriter, r *http.Request, _ api.ListSecretsParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.ListSecrets(r.Context()))
}

func (h *APIHandler) GetSecretStatus(w http.ResponseWriter, r *http.Request, secretKey api.SecretKey) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	status, err := h.adminSettings.GetSecretStatus(r.Context(), string(secretKey))
	if errors.Is(err, adminsettings.ErrSecretNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Secret not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, status)
}

func (h *APIHandler) SetSecret(w http.ResponseWriter, r *http.Request, secretKey api.SecretKey) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.SecretSetRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.SetSecret(r.Context(), string(secretKey), body))
}

func (h *APIHandler) RotateSecret(w http.ResponseWriter, r *http.Request, secretKey api.SecretKey) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	result, err := h.adminSettings.RotateSecret(r.Context(), string(secretKey))
	if errors.Is(err, adminsettings.ErrAsyncUnavailable) {
		writeAPIError(w, http.StatusServiceUnavailable, "service_unavailable", "Async jobs require database")
		return
	}
	if errors.Is(err, adminsettings.ErrSecretNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Secret not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusAccepted, result)
}

func (h *APIHandler) GetServerSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.GetServerSettings(r.Context()))
}

func (h *APIHandler) UpdateServerSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.ServerSettingsUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.UpdateServerSettings(r.Context(), body))
}

func (h *APIHandler) UploadServerCertificate(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.CertificateUploadRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.UploadServerCertificate(body))
}

func (h *APIHandler) GetSecurityPolicy(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.GetSecurityPolicy(r.Context()))
}

func (h *APIHandler) UpdateSecurityPolicy(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.SecurityPolicyUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.UpdateSecurityPolicy(r.Context(), body))
}

func (h *APIHandler) ListSendingProfiles(w http.ResponseWriter, r *http.Request, _ api.ListSendingProfilesParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminSettings.ListSendingProfiles(r.Context()))
}

func (h *APIHandler) CreateSendingProfile(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.SendingProfileCreate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusCreated, h.adminSettings.CreateSendingProfile(r.Context(), body))
}

func (h *APIHandler) GetSendingProfile(w http.ResponseWriter, r *http.Request, profileId api.ProfileId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	profile, err := h.adminSettings.GetSendingProfile(r.Context(), profileId)
	if errors.Is(err, adminsettings.ErrSendingProfileNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Sending profile not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, profile)
}

func (h *APIHandler) UpdateSendingProfile(w http.ResponseWriter, r *http.Request, profileId api.ProfileId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.SendingProfileUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	profile, err := h.adminSettings.UpdateSendingProfile(r.Context(), profileId, body)
	if errors.Is(err, adminsettings.ErrSendingProfileNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Sending profile not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, profile)
}

func (h *APIHandler) DeleteSendingProfile(w http.ResponseWriter, r *http.Request, profileId api.ProfileId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	if err := h.adminSettings.DeleteSendingProfile(r.Context(), profileId); errors.Is(err, adminsettings.ErrSendingProfileNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Sending profile not found")
		return
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
