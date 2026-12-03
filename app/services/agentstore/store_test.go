package agentstore_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/agentstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openTestStore(t *testing.T) *agentstore.Store {
	t.Helper()
	ctx := t.Context()

	// A per-test temp file avoids the shared-cache in-memory DB's connection-
	// lifecycle race (schema can vanish between Migrate's close and Open's
	// first connection once no connection keeps the named memory DB alive).
	dsn := t.TempDir() + "/agent.db"

	require.NoError(t, agentstore.Migrate(ctx, dsn))

	store, err := agentstore.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestOutboxRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := openTestStore(t)

	// Nothing pending yet.
	_, _, _, ok, err := store.NextPendingEvent(ctx)
	require.NoError(t, err)
	assert.False(t, ok)

	id, err := store.EnqueueEvent(ctx, "agent.heartbeat", map[string]any{"seq": float64(1)})
	require.NoError(t, err)
	assert.NotZero(t, id)

	gotID, kind, payload, ok, err := store.NextPendingEvent(ctx)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, id, gotID)
	assert.Equal(t, "agent.heartbeat", kind)
	assert.Equal(t, float64(1), payload["seq"])

	require.NoError(t, store.MarkDelivered(ctx, id))

	// Delivered events are retained (soft) but no longer "pending".
	_, _, _, ok, err = store.NextPendingEvent(ctx)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestOutboxMarkFailedReschedulesRetry(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := openTestStore(t)

	id, err := store.EnqueueEvent(ctx, "agent.event", map[string]any{"k": "v"})
	require.NoError(t, err)

	require.NoError(t, store.MarkFailed(ctx, id, "dial refused"))

	// next_attempt_at was pushed into the future; the row is not yet ready.
	_, _, _, ok, err := store.NextPendingEvent(ctx)
	require.NoError(t, err)
	assert.False(t, ok, "failed event should not be immediately re-pending")
}

func TestStateGetSetRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := openTestStore(t)

	_, ok, err := store.GetState(ctx, "last_heartbeat_at")
	require.NoError(t, err)
	assert.False(t, ok)

	require.NoError(t, store.SetState(ctx, "last_heartbeat_at", "2026-07-19T00:00:00Z"))
	value, ok, err := store.GetState(ctx, "last_heartbeat_at")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "2026-07-19T00:00:00Z", value)

	// Upsert overwrites.
	require.NoError(t, store.SetState(ctx, "last_heartbeat_at", "2026-07-19T01:00:00Z"))
	value, ok, err = store.GetState(ctx, "last_heartbeat_at")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "2026-07-19T01:00:00Z", value)
}

func TestAppendLogIndexAndSoftDelete(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store := openTestStore(t)

	id, err := store.AppendLogIndex(ctx, "kcaddyd", "connected", map[string]any{"session_id": "s1"}, "cursor-1")
	require.NoError(t, err)
	assert.NotZero(t, id)

	// Soft delete must not error and must not hard-remove the row (no reader
	// API is exposed yet; the assertion here is that the call succeeds and
	// can be issued again idempotently against the same id).
	require.NoError(t, store.SoftDeleteLogIndex(ctx, id))
	require.NoError(t, store.SoftDeleteLogIndex(ctx, id))
}

func TestResolveDefaultPathHonoursEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KCADDY_AGENT_DB_PATH", dir+"/sub/agent.db")

	path, err := agentstore.ResolveDefaultPath()
	require.NoError(t, err)
	assert.Equal(t, dir+"/sub/agent.db", path)
}

func TestResolveDefaultPathUnderXDGStateHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KCADDY_AGENT_DB_PATH", "")
	t.Setenv("XDG_STATE_HOME", dir)

	path, err := agentstore.ResolveDefaultPath()
	require.NoError(t, err)
	assert.Equal(t, dir+"/kcaddy/agent.db", path)
}
