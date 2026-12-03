package agentws_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/http/agentws"
	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

const testPepper = "handler-test-pepper"

func newTestServer(t *testing.T, registry *agentws.AgentRegistry, handler *agentws.Handler) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(handler.ServeHTTP))
	t.Cleanup(srv.Close)
	return srv, "ws" + strings.TrimPrefix(srv.URL, "http")
}

func dialWithBearer(t *testing.T, ctx context.Context, url, token string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	header := http.Header{}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header})
}

func TestHandlerRejectsMissingBearer(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry(testPepper)
	_, err := registry.RegisterBootstrapAgent("bootstrap", "the-token")
	require.NoError(t, err)
	handler := agentws.NewHandler(registry)

	_, wsURL := newTestServer(t, registry, handler)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, resp, err := dialWithBearer(t, ctx, wsURL, "")
	require.Error(t, err)
	if resp != nil {
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	}
}

func TestHandlerRejectsWrongBearer(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry(testPepper)
	_, err := registry.RegisterBootstrapAgent("bootstrap", "the-token")
	require.NoError(t, err)
	handler := agentws.NewHandler(registry)

	_, wsURL := newTestServer(t, registry, handler)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, resp, err := dialWithBearer(t, ctx, wsURL, "not-the-token")
	require.Error(t, err)
	if resp != nil {
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	}
}

func TestHandlerRejectsBrowserOrigin(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry(testPepper)
	_, err := registry.RegisterBootstrapAgent("bootstrap", "the-token")
	require.NoError(t, err)
	handler := agentws.NewHandler(registry)

	_, wsURL := newTestServer(t, registry, handler)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	header := http.Header{}
	header.Set("Authorization", "Bearer the-token")
	header.Set("Origin", "http://evil.example")
	_, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: header})
	require.Error(t, err)
	if resp != nil {
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
	}
}

func TestHandlerFullHandshakeAndHeartbeat(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry(testPepper)
	agentID, err := registry.RegisterBootstrapAgent("bootstrap", "the-token")
	require.NoError(t, err)
	handler := agentws.NewHandler(registry)

	_, wsURL := newTestServer(t, registry, handler)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := dialWithBearer(t, ctx, wsURL, "the-token")
	require.NoError(t, err)
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	// 1. receive server challenge
	_, data, err := conn.Read(ctx)
	require.NoError(t, err)
	challengeEnv, err := agentproto.Decode(data)
	require.NoError(t, err)
	require.Equal(t, agentproto.TypeHello, challengeEnv.Type)
	challengePayload, err := agentproto.DecodePayload[agentproto.HelloChallengePayload](challengeEnv)
	require.NoError(t, err)
	require.NotEmpty(t, challengePayload.Challenge)

	// 2. respond with proof
	proof := agentproto.ComputeProof("the-token", challengePayload.Challenge)
	helloResp, err := agentproto.NewEnvelope(agentproto.TypeHello, "control", nil).WithPayload(agentproto.HelloResponsePayload{
		AgentID:   agentID,
		Version:   "0.1.0",
		Challenge: challengePayload.Challenge,
		Proof:     proof,
	})
	require.NoError(t, err)
	encoded, err := agentproto.Encode(helloResp)
	require.NoError(t, err)
	require.NoError(t, conn.Write(ctx, websocket.MessageText, encoded))

	// 3. receive welcome
	_, data, err = conn.Read(ctx)
	require.NoError(t, err)
	welcomeEnv, err := agentproto.Decode(data)
	require.NoError(t, err)
	require.Equal(t, agentproto.TypeWelcome, welcomeEnv.Type)
	welcomePayload, err := agentproto.DecodePayload[agentproto.WelcomePayload](welcomeEnv)
	require.NoError(t, err)
	require.NotEmpty(t, welcomePayload.SessionID)
	require.Equal(t, agentws.DefaultHeartbeatIntervalSec, welcomePayload.HeartbeatIntervalSec)

	require.Equal(t, 1, registry.ConnCount(agentID))

	// 4. heartbeat -> ack
	hb := agentproto.NewEnvelope(agentproto.TypeHeartbeat, "control", nil)
	hbData, err := agentproto.Encode(hb)
	require.NoError(t, err)
	require.NoError(t, conn.Write(ctx, websocket.MessageText, hbData))

	_, data, err = conn.Read(ctx)
	require.NoError(t, err)
	ackEnv, err := agentproto.Decode(data)
	require.NoError(t, err)
	require.Equal(t, agentproto.TypeHeartbeatAck, ackEnv.Type)
}

func TestHandlerHandshakeRejectsBadProof(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry(testPepper)
	agentID, err := registry.RegisterBootstrapAgent("bootstrap", "the-token")
	require.NoError(t, err)
	handler := agentws.NewHandler(registry)

	_, wsURL := newTestServer(t, registry, handler)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := dialWithBearer(t, ctx, wsURL, "the-token")
	require.NoError(t, err)
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()

	_, data, err := conn.Read(ctx)
	require.NoError(t, err)
	challengeEnv, err := agentproto.Decode(data)
	require.NoError(t, err)
	challengePayload, err := agentproto.DecodePayload[agentproto.HelloChallengePayload](challengeEnv)
	require.NoError(t, err)

	helloResp, err := agentproto.NewEnvelope(agentproto.TypeHello, "control", nil).WithPayload(agentproto.HelloResponsePayload{
		AgentID:   agentID,
		Challenge: challengePayload.Challenge,
		Proof:     "not-a-valid-proof",
	})
	require.NoError(t, err)
	encoded, err := agentproto.Encode(helloResp)
	require.NoError(t, err)
	require.NoError(t, conn.Write(ctx, websocket.MessageText, encoded))

	// Server must close the connection instead of sending welcome.
	_, _, err = conn.Read(ctx)
	require.Error(t, err)
}

func TestHandlerUpgradeRateLimitPerIP(t *testing.T) {
	t.Parallel()

	registry := agentws.NewRegistry(testPepper)
	_, err := registry.RegisterBootstrapAgent("bootstrap", "the-token")
	require.NoError(t, err)
	handler := agentws.NewHandler(registry)
	handler.SetRateLimit(1, 1) // 1 upgrade allowed, then limited

	_, wsURL := newTestServer(t, registry, handler)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn1, _, err := dialWithBearer(t, ctx, wsURL, "the-token")
	require.NoError(t, err)
	defer func() { _ = conn1.Close(websocket.StatusNormalClosure, "") }()

	_, resp, err := dialWithBearer(t, ctx, wsURL, "the-token")
	require.Error(t, err, "second immediate upgrade from the same IP must be rate limited")
	if resp != nil {
		require.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
	}
}
