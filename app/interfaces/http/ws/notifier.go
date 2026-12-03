package ws

import "github.com/3a9f6a8896/kcaddy2/app/port"

// Compile-time proof that Hub satisfies the Notifier port.
var _ port.Notifier = (*Hub)(nil)

// BroadcastSessionRevoked implements port.Notifier.
func (h *Hub) BroadcastSessionRevoked(sessionToken string) {
	h.PublishToSession(sessionToken, "session", NewEnvelope(TypeSessionRevoked, "session", map[string]any{
		"reason": "session_invalidated",
	}))
}

// BroadcastRowAppend implements port.Notifier.
func (h *Hub) BroadcastRowAppend(tableTopic, rowID string) {
	h.Publish(tableTopic, NewEnvelope(TypeRowAppend, tableTopic, map[string]any{"id": rowID}))
}

// BroadcastRowRemove implements port.Notifier.
func (h *Hub) BroadcastRowRemove(tableTopic, rowID string) {
	h.Publish(tableTopic, NewEnvelope(TypeRowRemove, tableTopic, map[string]any{"id": rowID}))
}

// BroadcastRecordPatch implements port.Notifier.
func (h *Hub) BroadcastRecordPatch(topic, recordID string) {
	h.Publish(topic, NewEnvelope(TypeRecordPatch, topic, map[string]any{"id": recordID}))
}
