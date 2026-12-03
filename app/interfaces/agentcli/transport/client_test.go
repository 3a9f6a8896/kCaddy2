package transport

// White-box tests: Client's reconnect/session internals depend on the unexported
// wsConn/dialFunc seams, so this file lives in package transport (not transport_test)
// to construct fakes against them directly.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeConn is an in-memory wsConn: reads come from a channel the test feeds,
// writes append to a slice the test can inspect.
type fakeConn struct {
	mu      sync.Mutex
	inbox   chan []byte
	written [][]byte
	closed  bool
}

func newFakeConn() *fakeConn {
	return &fakeConn{inbox: make(chan []byte, 16)}
}

func (f *fakeConn) push(env agentproto.Envelope) {
	data, err := agentproto.Encode(env)
	if err != nil {
		panic(err)
	}
	f.inbox <- data
}

func (f *fakeConn) Read(ctx context.Context) (websocket.MessageType, []byte, error) {
	select {
	case data, ok := <-f.inbox:
		if !ok {
			return 0, nil, errors.New("fakeConn: closed")
		}
		return websocket.MessageText, data, nil
	case <-ctx.Done():
		return 0, nil, ctx.Err()
	}
}

func (f *fakeConn) Write(_ context.Context, _ websocket.MessageType, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return errors.New("fakeConn: write on closed conn")
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	f.written = append(f.written, cp)
	return nil
}

func (f *fakeConn) Close(websocket.StatusCode, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.closed {
		f.closed = true
		close(f.inbox)
	}
	return nil
}

func (f *fakeConn) writtenEnvelopes() []agentproto.Envelope {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]agentproto.Envelope, 0, len(f.written))
	for _, data := range f.written {
		env, err := agentproto.Decode(data)
		if err == nil {
			out = append(out, env)
		}
	}
	return out
}

func noSleep(_ context.Context, _ time.Duration) bool { return true }

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestClientHandshakeSendsValidProof(t *testing.T) {
	t.Parallel()

	conn := newFakeConn()
	challenge, err := agentproto.GenerateChallenge()
	require.NoError(t, err)
	conn.push(mustEnvelope(t, agentproto.TypeHello, agentproto.HelloChallengePayload{Challenge: challenge}))
	conn.push(mustEnvelope(t, agentproto.TypeWelcome, agentproto.WelcomePayload{SessionID: "s1", HeartbeatIntervalSec: 1}))

	c := New(Config{Token: "the-token", AgentID: "a1"}.WithDefaults())

	welcome, err := c.handshake(context.Background(), conn)
	require.NoError(t, err)
	assert.Equal(t, "s1", welcome.SessionID)

	written := conn.writtenEnvelopes()
	require.Len(t, written, 1)
	assert.Equal(t, agentproto.TypeHello, written[0].Type)
	resp, err := agentproto.DecodePayload[agentproto.HelloResponsePayload](written[0])
	require.NoError(t, err)
	assert.True(t, agentproto.VerifyProof("the-token", challenge, resp.Proof))
}

func TestClientHandshakeFailsOnServerError(t *testing.T) {
	t.Parallel()

	conn := newFakeConn()
	challenge, err := agentproto.GenerateChallenge()
	require.NoError(t, err)
	conn.push(mustEnvelope(t, agentproto.TypeHello, agentproto.HelloChallengePayload{Challenge: challenge}))
	conn.push(mustEnvelope(t, agentproto.TypeError, agentproto.ErrorPayload{Code: "unauthorized", Message: "bad proof"}))

	c := New(Config{Token: "the-token"}.WithDefaults())
	_, err = c.handshake(context.Background(), conn)
	require.Error(t, err)
}

func TestClientReconnectsWithBackoffAfterDialFailures(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	dial := func(ctx context.Context, url string, header http.Header) (wsConn, error) {
		attempts.Add(1)
		return nil, errors.New("dial refused")
	}

	var recorded []error
	var mu sync.Mutex

	tinySleep := func(ctx context.Context, _ time.Duration) bool {
		return sleepCtx(ctx, time.Millisecond)
	}

	c := New(Config{MgtURL: "wss://example", Token: "tok"}.WithDefaults(),
		WithDialer(dial),
		WithSleeper(tinySleep),
		WithLogger(quietLogger()),
		WithOnReconnectAttempt(func(attempt int, err error) {
			mu.Lock()
			defer mu.Unlock()
			recorded = append(recorded, err)
		}),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	// Run blocks until ctx is cancelled since dial always fails; with noSleep the
	// reconnect loop spins fast, so the timeout is enough to observe many attempts.
	err := c.Run(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	assert.GreaterOrEqual(t, int(attempts.Load()), 2, "expected multiple reconnect attempts")
	mu.Lock()
	defer mu.Unlock()
	assert.Len(t, recorded, int(attempts.Load()), "onReconnectAttempt must fire once per failed dial")
}

func TestClientStopsOnContextCancelDuringBackoffSleep(t *testing.T) {
	t.Parallel()

	dial := func(ctx context.Context, url string, header http.Header) (wsConn, error) {
		return nil, errors.New("dial refused")
	}

	blockingSleep := func(ctx context.Context, d time.Duration) bool {
		<-ctx.Done()
		return false
	}

	c := New(Config{MgtURL: "wss://example", Token: "tok"}.WithDefaults(),
		WithDialer(dial),
		WithSleeper(blockingSleep),
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	time.Sleep(20 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after context cancellation")
	}
}

func TestClientFullSessionHeartbeatAndCommand(t *testing.T) {
	t.Parallel()

	conn := newFakeConn()
	challenge, err := agentproto.GenerateChallenge()
	require.NoError(t, err)
	conn.push(mustEnvelope(t, agentproto.TypeHello, agentproto.HelloChallengePayload{Challenge: challenge}))
	conn.push(mustEnvelope(t, agentproto.TypeWelcome, agentproto.WelcomePayload{SessionID: "s1", HeartbeatIntervalSec: 1}))
	conn.push(mustEnvelope(t, agentproto.TypeCommand, agentproto.CommandPayload{CommandID: "c1", Op: "ping"}))

	dial := func(ctx context.Context, url string, header http.Header) (wsConn, error) {
		assert.Equal(t, "Bearer the-token", header.Get("Authorization"))
		return conn, nil
	}

	welcomeCh := make(chan agentproto.WelcomePayload, 1)
	c := New(Config{MgtURL: "wss://example", Token: "the-token"}.WithDefaults(),
		WithDialer(dial),
		WithSleeper(noSleep),
		WithOnWelcome(func(w agentproto.WelcomePayload) { welcomeCh <- w }),
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()

	select {
	case w := <-welcomeCh:
		assert.Equal(t, "s1", w.SessionID)
	case <-time.After(2 * time.Second):
		t.Fatal("handshake did not complete")
	}

	require.Eventually(t, func() bool {
		for _, env := range conn.writtenEnvelopes() {
			if env.Type == agentproto.TypeCommandResult {
				return true
			}
		}
		return false
	}, 2*time.Second, 10*time.Millisecond, "expected a command result to be written")

	found := false
	for _, env := range conn.writtenEnvelopes() {
		if env.Type == agentproto.TypeCommandResult {
			result, err := agentproto.DecodePayload[agentproto.CommandResultPayload](env)
			require.NoError(t, err)
			assert.Equal(t, "c1", result.CommandID)
			assert.Equal(t, agentproto.CommandResultOK, result.Status)
			found = true
		}
	}
	assert.True(t, found)

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not exit after cancel")
	}
}

func TestClientEnqueueEventDropsWhenFull(t *testing.T) {
	t.Parallel()

	c := New(Config{OutboxBuffer: 1}.WithDefaults())
	assert.True(t, c.EnqueueEvent("k1", nil))
	assert.False(t, c.EnqueueEvent("k2", nil), "second enqueue must be dropped once buffer is full")
}

func mustEnvelope(t *testing.T, msgType string, payload any) agentproto.Envelope {
	t.Helper()
	env, err := agentproto.NewEnvelope(msgType, "control", nil).WithPayload(payload)
	require.NoError(t, err)
	return env
}
