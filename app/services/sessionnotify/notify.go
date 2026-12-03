// Package sessionnotify broadcasts forced session invalidation over WebSocket.
//
// Emit session.revoked when the server invalidates a session the client did not
// voluntarily end (profile/admin revoke, password change on other sessions).
// Do NOT call from POST /auth/logout — voluntary sign-out must not push WS
// (openapi-notes.md L56–59).
package sessionnotify

import "github.com/3a9f6a8896/kcaddy2/app/port"

// RevokeSessionsAndNotify broadcasts session.revoked for each token via n.
// Safe to call with a nil notifier (memory mode — no WS hub available).
func RevokeSessionsAndNotify(n port.Notifier, tokens ...string) {
	if n == nil {
		return
	}
	for _, token := range tokens {
		if token != "" {
			n.BroadcastSessionRevoked(token)
		}
	}
}
