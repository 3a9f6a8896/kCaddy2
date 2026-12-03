package ws_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/ws"
)

func TestBroadcastSessionRevokedEnvelope(t *testing.T) {
	t.Parallel()
	env := ws.NewEnvelope(ws.TypeSessionRevoked, "session", map[string]any{"reason": "session_invalidated"})
	if env.Type != "session.revoked" {
		t.Fatalf("type=%q", env.Type)
	}
	if env.Topic != "session" {
		t.Fatalf("topic=%q", env.Topic)
	}
}
