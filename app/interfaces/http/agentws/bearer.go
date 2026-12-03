package agentws

import (
	"net/http"
	"strings"
)

// BearerFromRequest extracts the agent token from the Authorization header only.
// Unlike ws.BearerFromRequest (browser sessions), agentws never accepts a cookie
// or a Sec-WebSocket-Protocol-encoded token — agents are not browsers.
func BearerFromRequest(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
}

// originAllowed denies any request carrying a browser-style Origin header — agents
// are not browsers and never set Origin. An empty Origin is required.
func originAllowed(r *http.Request) bool {
	return r.Header.Get("Origin") == ""
}
