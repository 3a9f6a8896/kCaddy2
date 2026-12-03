package httpapi

import (
	"errors"
	"net/http"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// ListApiKeys handles GET /auth/keys.
func (h *APIHandler) ListApiKeys(w http.ResponseWriter, r *http.Request, _ api.ListApiKeysParams) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if h.apiKeys == nil {
		writeAPIError(w, http.StatusNotImplemented, "not_implemented", "API keys not available")
		return
	}

	userID := uuid.UUID(session.ProfileID)
	list, err := h.apiKeys.List(r.Context(), userID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Failed to list API keys")
		return
	}
	writeAPIJSON(w, http.StatusOK, list)
}

// CreateApiKey handles POST /auth/keys.
func (h *APIHandler) CreateApiKey(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if h.apiKeys == nil {
		writeAPIError(w, http.StatusNotImplemented, "not_implemented", "API keys not available")
		return
	}

	var body api.ApiKeyCreateRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	if body.Label == "" {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "label is required")
		return
	}

	userID := uuid.UUID(session.ProfileID)
	created, err := h.apiKeys.Create(r.Context(), userID, body.Label, time.Now().UTC())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Failed to create API key")
		return
	}
	writeAPIJSON(w, http.StatusCreated, created)
}

// RevokeApiKey handles DELETE /auth/keys/{keyId}.
func (h *APIHandler) RevokeApiKey(w http.ResponseWriter, r *http.Request, keyId openapi_types.UUID) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if h.apiKeys == nil {
		writeAPIError(w, http.StatusNotImplemented, "not_implemented", "API keys not available")
		return
	}

	userID := uuid.UUID(session.ProfileID)
	if err := h.apiKeys.Revoke(r.Context(), userID, uuid.UUID(keyId), time.Now().UTC()); err != nil {
		if errors.Is(err, port.ErrNotFound) {
			writeAPIError(w, http.StatusNotFound, "not_found", "API key not found")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Failed to revoke API key")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ExchangeClientToken handles POST /auth/token.
func (h *APIHandler) ExchangeClientToken(w http.ResponseWriter, r *http.Request) {
	var body api.ClientTokenRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	if body.ApiKey == "" {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "api_key is required")
		return
	}

	result, err := h.auth.ExchangeAPIKey(body.ApiKey)
	if err != nil {
		status, code, msg := authErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

// RefreshClientToken handles POST /auth/token/refresh.
func (h *APIHandler) RefreshClientToken(w http.ResponseWriter, r *http.Request) {
	var body api.ClientTokenRefreshRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	if body.RefreshToken == "" {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "refresh_token is required")
		return
	}

	result, err := h.auth.RefreshClientToken(body.RefreshToken)
	if err != nil {
		if errors.Is(err, port.ErrTokenReplayed) {
			writeAPIError(w, http.StatusUnauthorized, "token_replayed", "Refresh token replayed; re-authenticate with your API key")
			return
		}
		status, code, msg := authErrToHTTP(err)
		writeAPIError(w, status, code, msg)
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}
