package ws

import "time"

// Message types for live invalidation.
const (
	TypeSessionRevoked    = "session.revoked"
	TypeRowAppend         = "row.append"
	TypeRowRemove         = "row.remove"
	TypeRecordPatch       = "record.patch"
	TypeInvalidate        = "invalidate"
	TypeOperationProgress = "operation.progress"
)

// Envelope is the canonical server→client WebSocket payload.
type Envelope struct {
	Type    string         `json:"type"`
	Topic   string         `json:"topic"`
	Payload map[string]any `json:"payload,omitempty"`
	TS      time.Time      `json:"ts"`
}

// NewEnvelope builds a message with UTC timestamp.
func NewEnvelope(msgType, topic string, payload map[string]any) Envelope {
	if payload == nil {
		payload = map[string]any{}
	}
	return Envelope{
		Type:    msgType,
		Topic:   topic,
		Payload: payload,
		TS:      time.Now().UTC(),
	}
}
