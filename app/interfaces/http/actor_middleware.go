package httpapi

import (
	"net/http"

	"github.com/3a9f6a8896/kcaddy2/app/port"
	"github.com/3a9f6a8896/kcaddy2/app/services/authctx"
)

// actorMiddleware attaches the resolved bearer actor to request context.
func actorMiddleware(authSvc port.Auth) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if token := bearerToken(r); token != "" {
				if actor, ok := authSvc.ResolveActor(token); ok {
					r = r.WithContext(authctx.WithActor(r.Context(), actor))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
