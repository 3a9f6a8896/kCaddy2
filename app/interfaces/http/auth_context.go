package httpapi

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

type sessionContext struct {
	Username  string
	IsAdmin   bool
	ProfileID openapi_types.UUID
	Token     string
}

func (h *APIHandler) bearerSession(r *http.Request) (sessionContext, bool) {
	token := bearerToken(r)
	if token == "" {
		return sessionContext{}, false
	}

	username, isAdmin, profileID, err := h.auth.ResolveBearer(token)
	if err != nil {
		return sessionContext{}, false
	}

	return sessionContext{
		Username:  username,
		IsAdmin:   isAdmin,
		ProfileID: profileID,
		Token:     token,
	}, true
}

func (h *APIHandler) requireAuth(w http.ResponseWriter, r *http.Request) (sessionContext, bool) {
	session, ok := h.bearerSession(r)
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return sessionContext{}, false
	}
	return session, true
}

func (h *APIHandler) requireAdmin(w http.ResponseWriter, r *http.Request) (sessionContext, bool) {
	session, ok := h.requireAuth(w, r)
	if !ok {
		return sessionContext{}, false
	}
	if !session.IsAdmin {
		writeAPIError(w, http.StatusForbidden, "forbidden", "Insufficient permissions")
		return sessionContext{}, false
	}
	return session, true
}
