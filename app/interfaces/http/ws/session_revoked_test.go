package ws_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/ws"
	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

func TestSessionRevokedDeliveredToSubscriber(t *testing.T) {
	t.Parallel()

	const token = "opaque-session-token-for-test"
	hub := ws.NewHub()
	handler := &ws.Handler{
		Hub: hub,
		Auth: func(_ *http.Request) (string, bool) {
			return token, true
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(handler.ServeHTTP))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	require.NoError(t, err)
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// Dial returns once the 101 upgrade completes, before the handler has called
	// Hub.Register, so a single publish can be dropped. Republish until the
	// subscriber receives one.
	pubCtx, stopPub := context.WithCancel(ctx)
	pubDone := make(chan struct{})
	go func() {
		defer close(pubDone)
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for {
			hub.PublishToSession(token, "session", ws.NewEnvelope(ws.TypeSessionRevoked, "session", map[string]any{
				"reason": "session_invalidated",
			}))
			select {
			case <-pubCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	defer func() { stopPub(); <-pubDone }()

	_, msg, err := conn.Read(ctx)
	require.NoError(t, err)

	var env ws.Envelope
	require.NoError(t, json.Unmarshal(msg, &env))
	require.Equal(t, ws.TypeSessionRevoked, env.Type)
	require.Equal(t, "session", env.Topic)
}
