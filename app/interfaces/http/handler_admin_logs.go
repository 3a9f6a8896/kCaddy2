package httpapi

import (
	"errors"
	"net/http"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	adminlogs "github.com/3a9f6a8896/kcaddy2/app/services/admin/logs"
	"github.com/google/uuid"
)

func (h *APIHandler) DeleteEvents(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}
	var body api.BulkIdRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminLogs.DeleteEvents(body, deletedByFromSession(session)))
}

func (h *APIHandler) ListEvents(w http.ResponseWriter, r *http.Request, params api.ListEventsParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminLogs.ListEvents(params))
}

func (h *APIHandler) DeleteEvent(w http.ResponseWriter, r *http.Request, eventId api.EventId) {
	session, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}
	if err := h.adminLogs.DeleteEvent(eventId, deletedByFromSession(session)); errors.Is(err, adminlogs.ErrEventNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Event not found")
		return
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) GetEvent(w http.ResponseWriter, r *http.Request, eventId api.EventId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	event, err := h.adminLogs.GetEvent(eventId)
	if errors.Is(err, adminlogs.ErrEventNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Event not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, event)
}

func (h *APIHandler) RunHealthCheck(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.HealthCheckRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminLogs.RunHealthCheck(body))
}

func (h *APIHandler) ListWebhooks(w http.ResponseWriter, r *http.Request, _ api.ListWebhooksParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminLogs.ListWebhooks())
}

func (h *APIHandler) CreateWebhook(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.WebhookCreate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusCreated, h.adminLogs.CreateWebhook(r.Context(), body))
}

func (h *APIHandler) DeleteWebhook(w http.ResponseWriter, r *http.Request, webhookId api.WebhookId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	if err := h.adminLogs.DeleteWebhook(r.Context(), webhookId); errors.Is(err, adminlogs.ErrWebhookNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Webhook not found")
		return
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) GetWebhook(w http.ResponseWriter, r *http.Request, webhookId api.WebhookId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	webhook, err := h.adminLogs.GetWebhook(webhookId)
	if errors.Is(err, adminlogs.ErrWebhookNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Webhook not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, webhook)
}

func (h *APIHandler) UpdateWebhook(w http.ResponseWriter, r *http.Request, webhookId api.WebhookId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.WebhookUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	webhook, err := h.adminLogs.UpdateWebhook(r.Context(), webhookId, body)
	if errors.Is(err, adminlogs.ErrWebhookNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Webhook not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, webhook)
}

func (h *APIHandler) TestWebhook(w http.ResponseWriter, r *http.Request, webhookId api.WebhookId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	result, err := h.adminLogs.TestWebhook(webhookId)
	if errors.Is(err, adminlogs.ErrWebhookNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Webhook not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

func (h *APIHandler) DeleteWeblogs(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.BulkIdRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminLogs.DeleteWeblogs(body))
}

func (h *APIHandler) ListWeblogs(w http.ResponseWriter, r *http.Request, params api.ListWeblogsParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminLogs.ListWeblogs(params))
}

func (h *APIHandler) DeleteWeblog(w http.ResponseWriter, r *http.Request, weblogId api.WeblogId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	if err := h.adminLogs.DeleteWeblog(weblogId); errors.Is(err, adminlogs.ErrWeblogNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Weblog not found")
		return
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) GetWeblog(w http.ResponseWriter, r *http.Request, weblogId api.WeblogId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	weblog, err := h.adminLogs.GetWeblog(weblogId)
	if errors.Is(err, adminlogs.ErrWeblogNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Weblog not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, weblog)
}

func (h *APIHandler) GetBadgeCounts(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminLogs.GetBadgeCounts(session.ProfileID))
}

func (h *APIHandler) MarkTabSeen(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}
	var body api.BadgeMarkSeen
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	topic := string(body.Topic)
	if topic != "events" && topic != "weblogs" {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Unknown topic")
		return
	}
	if err := h.adminLogs.MarkTabSeen(session.ProfileID, topic); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func deletedByFromSession(session sessionContext) uuid.NullUUID {
	return uuid.NullUUID{UUID: uuid.UUID(session.ProfileID), Valid: true}
}
