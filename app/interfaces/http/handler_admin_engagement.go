package httpapi

import (
	"errors"
	"io"
	"net/http"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	adminengagement "github.com/3a9f6a8896/kcaddy2/app/services/admin/engagement"
)

func (h *APIHandler) ExportFullBackup(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminEngagement.ExportFullBackup())
}

func (h *APIHandler) ImportFullBackup(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	body, err := adminengagement.ParseImportPayload(raw)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	result, err := h.adminEngagement.ImportFullBackup(body)
	if errors.Is(err, adminengagement.ErrBackupDataRequired) {
		writeAPIError(w, http.StatusUnprocessableEntity, "confirm_required", "Import requires data.confirm_overwrite")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

func (h *APIHandler) ExportEntityBackup(w http.ResponseWriter, r *http.Request, entity api.BackupEntity) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminEngagement.ExportEntityBackup(entity))
}

func (h *APIHandler) ImportEntityBackup(w http.ResponseWriter, r *http.Request, entity api.BackupEntity) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminEngagement.ImportEntityBackup(entity))
}

func (h *APIHandler) DeleteEngagements(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.BulkIdRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminEngagement.DeleteEngagements(body))
}

func (h *APIHandler) ListEngagements(w http.ResponseWriter, r *http.Request, _ api.ListEngagementsParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminEngagement.ListEngagements())
}

func (h *APIHandler) CreateEngagement(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.EngagementCreate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusCreated, h.adminEngagement.CreateEngagement(body))
}

func (h *APIHandler) DeleteEngagement(w http.ResponseWriter, r *http.Request, engagementId api.EngagementId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	if err := h.adminEngagement.DeleteEngagement(engagementId); errors.Is(err, adminengagement.ErrEngagementNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Engagement not found")
		return
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) GetEngagement(w http.ResponseWriter, r *http.Request, engagementId api.EngagementId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	engagement, err := h.adminEngagement.GetEngagement(engagementId)
	if errors.Is(err, adminengagement.ErrEngagementNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Engagement not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, engagement)
}

func (h *APIHandler) UpdateEngagement(w http.ResponseWriter, r *http.Request, engagementId api.EngagementId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.EngagementUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	engagement, err := h.adminEngagement.UpdateEngagement(engagementId, body)
	if errors.Is(err, adminengagement.ErrEngagementNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Engagement not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, engagement)
}

func (h *APIHandler) ListEngagementMembers(w http.ResponseWriter, r *http.Request, engagementId api.EngagementId, _ api.ListEngagementMembersParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	members, err := h.adminEngagement.ListMembers(engagementId)
	if errors.Is(err, adminengagement.ErrEngagementNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Engagement not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, members)
}

func (h *APIHandler) AssignEngagementMember(w http.ResponseWriter, r *http.Request, engagementId api.EngagementId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.EngagementMemberAssignRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	member, err := h.adminEngagement.AssignMember(engagementId, body)
	if errors.Is(err, adminengagement.ErrEngagementNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Engagement not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, member)
}

func (h *APIHandler) RemoveEngagementMember(w http.ResponseWriter, r *http.Request, engagementId api.EngagementId, userId api.UserId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	err := h.adminEngagement.RemoveMember(engagementId, userId)
	if errors.Is(err, adminengagement.ErrEngagementNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Engagement not found")
		return
	}
	if errors.Is(err, adminengagement.ErrMemberNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Engagement member not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
