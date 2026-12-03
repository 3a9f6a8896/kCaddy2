package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
)

// storeMaxBodyBytes caps the request body of every scenario store write (2 MiB).
const storeMaxBodyBytes = 2 << 20

// storeMutationGuard gates scenario store mutations: the CSRF header first, then
// the mgmt control bind gate.
func (e engagementEnv) storeMutationGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-KCaddy-Mgmt-Action") != "1" {
			writeStoreError(w, http.StatusForbidden, "forbidden", "X-KCaddy-Mgmt-Action: 1 required")
			return
		}
		if !e.controlAllowed(w) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

// storeBodyLimit caps the request body; decodeStoreJSON turns an overflow into 413.
func storeBodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, storeMaxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

// decodeStoreJSON decodes the JSON request body into v. On failure it writes the
// error response (413 past the body limit, else 400) and returns false.
func decodeStoreJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	err := json.NewDecoder(r.Body).Decode(v)
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeStoreError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds 2 MiB")
		return false
	}
	writeStoreError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
	return false
}

// writeStoreError writes the MgmtStoreError envelope. Optional setters attach
// issues, references or scenario_saved.
func writeStoreError(w http.ResponseWriter, status int, code, message string, with ...func(*api.MgmtStoreError)) {
	var body api.MgmtStoreError
	body.Error.Code, body.Error.Message = code, message
	for _, set := range with {
		set(&body)
	}
	writeJSON(w, status, body)
}

// storeNotImplemented answers 501 with the operation id as the message, so a
// caller can tell which stub matched.
func storeNotImplemented(w http.ResponseWriter, operationID string) {
	writeStoreError(w, http.StatusNotImplemented, "not_implemented", operationID)
}
