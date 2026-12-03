package agentcli

// White-box test: startTransport is unexported (deliberately not part of the
// package's public surface — it's an internal helper wired into `run`'s RunE).

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestStartTransportNoOpsWhenUnconfigured(t *testing.T) {
	t.Setenv("KCADDY_MGT_URL", "")
	t.Setenv("KCADDY_AGENT_TOKEN", "")

	wait, ok := startTransport(context.Background(), zap.NewNop(), nil)
	assert.False(t, ok)
	assert.Nil(t, wait)
}

func TestStartTransportRunsUntilCancelled(t *testing.T) {
	// An unreachable/invalid URL is fine here: the reconnect loop will fail to
	// dial repeatedly (with backoff) until ctx is cancelled — this only proves
	// startTransport wires the client's Run loop to ctx cancellation, mapping a
	// clean shutdown to a nil error.
	t.Setenv("KCADDY_MGT_URL", "ws://127.0.0.1:1/agents/ws")
	t.Setenv("KCADDY_AGENT_TOKEN", "tok")

	ctx, cancel := context.WithCancel(context.Background())
	wait, ok := startTransport(ctx, zap.NewNop(), nil)
	require.True(t, ok)
	require.NotNil(t, wait)

	time.AfterFunc(50*time.Millisecond, cancel)

	done := make(chan error, 1)
	go func() { done <- wait() }()

	select {
	case err := <-done:
		assert.NoError(t, err, "context-cancelled shutdown must not surface as an error")
	case <-time.After(5 * time.Second):
		t.Fatal("startTransport did not stop after context cancellation")
	}
}
