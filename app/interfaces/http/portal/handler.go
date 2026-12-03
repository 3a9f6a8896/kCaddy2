// Package portal provides the read-only Portal HTTP listener (separate from the main API server).
package portal

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	adminlogs "github.com/3a9f6a8896/kcaddy2/app/services/admin/logs"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// WeblogRecorder is called after each request to persist an audit record.
// Provided by the caller (server.go) to keep the portal package free of DB imports.
type WeblogRecorder func(method, path string, status, durationMs int32, occurredAt time.Time)

// Handler serves the redacted portal surface (weblogs, events — read-only, unauth).
type Handler struct {
	logs     *adminlogs.Service
	recorder WeblogRecorder // nil = no recording
}

// New returns a portal Handler.
func New(logs *adminlogs.Service, recorder WeblogRecorder) *Handler {
	return &Handler{logs: logs, recorder: recorder}
}

// Router builds the portal chi.Router.
func (h *Handler) Router() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(h.auditMiddleware)
	r.Get("/portal/events", h.listEvents)
	r.Get("/portal/weblogs", h.listWeblogs)
	return r
}

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	params := api.ListPortalEventsParams{}
	if c := r.URL.Query().Get("cursor"); c != "" {
		s := api.Cursor(c)
		params.Cursor = &s
	}
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.ParseInt(l, 10, 32); err == nil {
			v := api.Limit(n)
			params.Limit = &v
		}
	}
	writeJSON(w, http.StatusOK, h.logs.ListPortalEvents(params))
}

func (h *Handler) listWeblogs(w http.ResponseWriter, r *http.Request) {
	params := api.ListPortalWeblogsParams{}
	if c := r.URL.Query().Get("cursor"); c != "" {
		s := api.Cursor(c)
		params.Cursor = &s
	}
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.ParseInt(l, 10, 32); err == nil {
			v := api.Limit(n)
			params.Limit = &v
		}
	}
	writeJSON(w, http.StatusOK, h.logs.ListPortalWeblogs(params))
}

func (h *Handler) auditMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		if h.recorder == nil {
			return
		}
		status := int32(ww.Status())
		if status == 0 {
			status = http.StatusOK
		}
		path := r.URL.Path
		if r.URL.RawQuery != "" {
			path = path + "?" + r.URL.RawQuery
		}
		h.recorder(r.Method, path, status, int32(time.Since(start).Milliseconds()), start.UTC())
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
