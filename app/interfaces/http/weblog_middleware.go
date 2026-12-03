package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/ws"
	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/authctx"
	"github.com/3a9f6a8896/kcaddy2/app/services/store"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/gen"
	"github.com/3a9f6a8896/kcaddy2/app/services/store/stypes"
	"github.com/go-chi/chi/v5/middleware"
)

// weblogRecorder persists API requests and pushes live row.append for open admin tables.
func weblogRecorder(db *store.DB, authSvc port.Auth) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)

			if db == nil || !strings.HasPrefix(r.URL.Path, "/api/v1") {
				return
			}
			if r.URL.Path == "/api/v1/ws" {
				return
			}

			ip := r.RemoteAddr
			if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
				ip = strings.TrimSpace(strings.Split(fwd, ",")[0])
			}
			duration := int32(time.Since(start).Milliseconds())
			status := int32(ww.Status())
			if status == 0 {
				status = http.StatusOK
			}

			path := r.URL.Path
			if r.URL.RawQuery != "" {
				path = path + "?" + r.URL.RawQuery
			}

			headers := make(map[string]string, len(r.Header))
			for k, vals := range r.Header {
				headers[k] = strings.Join(vals, ", ")
			}
			headersJSON, _ := json.Marshal(headers)

			ctx := context.Background()
			userID, userAlias, sessionID, sessionLabel, authenticated := authctx.ActorSQLFields(authctx.Actor{}, false)
			if actor, ok := authctx.ActorFrom(r.Context()); ok {
				userID, userAlias, sessionID, sessionLabel, authenticated = authctx.ActorSQLFields(actor, true)
			} else if token := bearerToken(r); token != "" && authSvc != nil {
				if actor, ok := authSvc.ResolveActor(token); ok {
					userID, userAlias, sessionID, sessionLabel, authenticated = authctx.ActorSQLFields(actor, true)
				}
			}
			row, err := db.Q().InsertWeblog(ctx, gen.InsertWeblogParams{
				Method:         r.Method,
				Path:           path,
				StatusCode:     sql.NullInt32{Int32: status, Valid: true},
				DurationMs:     sql.NullInt32{Int32: duration, Valid: true},
				Ip:             sql.NullString{String: ip, Valid: ip != ""},
				RequestHeaders: stypes.NullRawJSON{RawMessage: headersJSON, Valid: len(headersJSON) > 0},
				UserID:         userID,
				UserAlias:      userAlias,
				SessionID:      sessionID,
				SessionLabel:   sessionLabel,
				Authenticated:  stypes.BoolInt(authenticated),
			})
			if err == nil {
				ws.BroadcastRowAppend("weblogs", row.ID.String())
			}
		})
	}
}
