package httpapi

import (
	"errors"
	"net/http"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	adminusers "github.com/3a9f6a8896/kcaddy2/app/services/admin/users"
)

func (h *APIHandler) DeleteUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.BulkIdRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminUsers.DeleteUsers(body))
}

func (h *APIHandler) ListUsers(w http.ResponseWriter, r *http.Request, _ api.ListUsersParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminUsers.ListUsers())
}

func (h *APIHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.UserCreate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	user, err := h.adminUsers.CreateUser(body)
	if errors.Is(err, adminusers.ErrRoleNotFound) {
		writeAPIError(w, http.StatusUnprocessableEntity, "validation_error", "Unknown role")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusCreated, user)
}

func (h *APIHandler) DeleteUser(w http.ResponseWriter, r *http.Request, userId api.UserId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	if err := h.adminUsers.DeleteUser(userId); errors.Is(err, adminusers.ErrUserNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "User not found")
		return
	} else if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) GetUser(w http.ResponseWriter, r *http.Request, userId api.UserId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	user, err := h.adminUsers.GetUser(userId)
	if errors.Is(err, adminusers.ErrUserNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, user)
}

func (h *APIHandler) UpdateUser(w http.ResponseWriter, r *http.Request, userId api.UserId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.UserUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	user, err := h.adminUsers.UpdateUser(userId, body)
	if errors.Is(err, adminusers.ErrUserNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if errors.Is(err, adminusers.ErrRoleNotFound) {
		writeAPIError(w, http.StatusUnprocessableEntity, "validation_error", "Unknown role")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, user)
}

func (h *APIHandler) SetUserPassword(w http.ResponseWriter, r *http.Request, userId api.UserId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.AdminSetPasswordRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	result, err := h.adminUsers.SetUserPassword(userId, body)
	if errors.Is(err, adminusers.ErrUserNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

func (h *APIHandler) RevokeUserSessions(w http.ResponseWriter, r *http.Request, userId api.UserId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	result, err := h.adminUsers.RevokeUserSessions(userId)
	if errors.Is(err, adminusers.ErrUserNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}

func (h *APIHandler) ListUserSessions(w http.ResponseWriter, r *http.Request, userId api.UserId, _ api.ListUserSessionsParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	list, err := h.adminUsers.ListUserSessions(userId)
	if errors.Is(err, adminusers.ErrUserNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, list)
}

func (h *APIHandler) RevokeUserSession(w http.ResponseWriter, r *http.Request, userId api.UserId, sessionId api.SessionId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	err := h.adminUsers.RevokeUserSession(userId, sessionId)
	if errors.Is(err, adminusers.ErrUserNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if errors.Is(err, adminusers.ErrUserSessionNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Session not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) ListUserTwoFactorDevices(w http.ResponseWriter, r *http.Request, userId api.UserId, _ api.ListUserTwoFactorDevicesParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	list, err := h.adminUsers.ListUserTwoFactorDevices(userId)
	if errors.Is(err, adminusers.ErrUserNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, list)
}

func (h *APIHandler) DeleteUserTwoFactorDevice(w http.ResponseWriter, r *http.Request, userId api.UserId, deviceId api.DeviceId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	err := h.adminUsers.DeleteUserTwoFactorDevice(userId, deviceId)
	if errors.Is(err, adminusers.ErrUserNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if errors.Is(err, adminusers.ErrUserDeviceNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Two-factor device not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) ListRoles(w http.ResponseWriter, r *http.Request, _ api.ListRolesParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	writeAPIJSON(w, http.StatusOK, h.adminUsers.ListRoles())
}

func (h *APIHandler) ListRoleUsers(w http.ResponseWriter, r *http.Request, roleId api.RoleId, _ api.ListRoleUsersParams) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	users, err := h.adminUsers.ListRoleUsers(roleId)
	if errors.Is(err, adminusers.ErrRoleNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Role not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, users)
}

func (h *APIHandler) AssignUsersToRole(w http.ResponseWriter, r *http.Request, roleId api.RoleId) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	var body api.RoleAssignmentRequest
	if err := decodeJSON(r, &body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "Invalid request body")
		return
	}
	result, err := h.adminUsers.AssignUsersToRole(roleId, body)
	if errors.Is(err, adminusers.ErrRoleNotFound) {
		writeAPIError(w, http.StatusNotFound, "not_found", "Role not found")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "internal_error", "Unexpected error")
		return
	}
	writeAPIJSON(w, http.StatusOK, result)
}
