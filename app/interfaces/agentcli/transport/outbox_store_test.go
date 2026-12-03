package transport_test

import (
	"context"
	"sync"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/interfaces/agentcli/transport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memOutboxStore struct {
	mu   sync.Mutex
	next []pendingEvent
}

type pendingEvent struct {
	id      int64
	kind    string
	payload map[string]any
}

func (m *memOutboxStore) EnqueueEvent(_ context.Context, kind string, payload map[string]any) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := int64(len(m.next) + 1)
	m.next = append(m.next, pendingEvent{id: id, kind: kind, payload: payload})
	return id, nil
}

func (m *memOutboxStore) NextPendingEvent(_ context.Context) (int64, string, map[string]any, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.next) == 0 {
		return 0, "", nil, false, nil
	}
	ev := m.next[0]
	m.next = m.next[1:]
	return ev.id, ev.kind, ev.payload, true, nil
}

func (m *memOutboxStore) MarkDelivered(_ context.Context, _ int64) error        { return nil }
func (m *memOutboxStore) MarkFailed(_ context.Context, _ int64, _ string) error { return nil }

func TestClientEnqueueUsesDurableOutboxWhenConfigured(t *testing.T) {
	store := &memOutboxStore{}
	client := transport.New(transport.Config{}, transport.WithEventOutbox(store))

	ok := client.EnqueueEvent("agent.event", map[string]any{"k": "v"})
	require.True(t, ok)

	store.mu.Lock()
	defer store.mu.Unlock()
	require.Len(t, store.next, 1)
	assert.Equal(t, "agent.event", store.next[0].kind)
	assert.Equal(t, "v", store.next[0].payload["k"])
}
