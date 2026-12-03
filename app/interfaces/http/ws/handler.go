package ws

import (
	"net/http"
	"strings"

	"github.com/3a9f6a8896/kcaddy2/app/platform/token"
	"github.com/coder/websocket"
)

// AuthFunc validates the HTTP upgrade request and returns the session access token.
type AuthFunc func(r *http.Request) (sessionToken string, ok bool)

// Handler serves GET /api/v1/ws upgrades.
type Handler struct {
	Hub  *Hub
	Auth AuthFunc
}

// ServeHTTP upgrades the connection when authorized.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !originAllowed(r) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}

	token, ok := h.Auth(r)
	if !ok || token == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: []string{"*"},
	})
	if err != nil {
		return
	}

	c := &Conn{ws: conn, hub: h.Hub, token: token, sessionID: sessionIDFromToken(token)}
	h.Hub.Register(c, "session", "weblogs", "events", "engagements", "admin/users")

	defer func() {
		h.Hub.Unregister(c)
		_ = conn.Close(websocket.StatusNormalClosure, "bye")
	}()

	for {
		_, _, err := conn.Read(r.Context())
		if err != nil {
			return
		}
	}
}

// BearerFromRequest extracts bearer token from cookie, Authorization, or Sec-WebSocket-Protocol.
func BearerFromRequest(r *http.Request) string {
	if c, err := r.Cookie(token.AccessTokenCookie); err == nil && c.Value != "" {
		return c.Value
	}
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	for _, p := range r.Header.Values("Sec-WebSocket-Protocol") {
		for _, part := range strings.Split(p, ",") {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(part, "bearer.") {
				return strings.TrimPrefix(part, "bearer.")
			}
		}
	}
	return ""
}

func sessionIDFromToken(tok string) string {
	_, sid, err := token.ParseAccessToken(tok)
	if err != nil {
		return ""
	}
	return sid.String()
}

func originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	host := r.Host
	if strings.Contains(origin, host) {
		return true
	}
	if strings.HasPrefix(origin, "http://localhost") || strings.HasPrefix(origin, "http://127.0.0.1") {
		return true
	}
	return false
}
