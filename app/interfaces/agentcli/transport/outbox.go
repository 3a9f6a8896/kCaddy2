package transport

import (
	"context"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentoutbox"
	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
)

// outbox queues agent.event frames for flush while connected. When store is
// non-nil, events are durable in SQLite; otherwise an in-memory bounded
// queue is used (tests / unconfigured daemon).
type outbox struct {
	store agentoutbox.Store
	ch    chan agentproto.EventPayload
}

func newOutbox(buffer int, store agentoutbox.Store) *outbox {
	if buffer <= 0 {
		buffer = DefaultOutboxBuffer
	}
	return &outbox{
		store: store,
		ch:    make(chan agentproto.EventPayload, buffer),
	}
}

// Enqueue adds an event. With a durable store, the row is written to SQLite and
// a wake signal is sent when the in-memory channel exists. Without a store,
// returns false when the buffer is full (newest event dropped).
func (o *outbox) Enqueue(ctx context.Context, ev agentproto.EventPayload) bool {
	if o.store != nil {
		if _, err := o.store.EnqueueEvent(ctx, ev.Kind, ev.Payload); err != nil {
			return false
		}
		if o.ch != nil {
			select {
			case o.ch <- ev:
			default:
			}
		}
		return true
	}
	select {
	case o.ch <- ev:
		return true
	default:
		return false
	}
}

// wake receives signals that new events may be ready to flush.
func (o *outbox) wake() <-chan agentproto.EventPayload {
	return o.ch
}
