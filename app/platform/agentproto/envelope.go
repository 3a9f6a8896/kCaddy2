// Package agentproto defines the egress agent WebSocket wire protocol shared by
// kcaddyd (app/interfaces/agentcli/transport) and kcaddy-mgt (app/interfaces/http/agentws).
// It has zero imports of app/{services,interfaces,core,workers,port} (platform-no-app)
// and carries protocol/contract types only — no server- or client-side connection state.
package agentproto

import (
	"encoding/json"
	"fmt"
	"time"
)

// Message types for the agent egress WebSocket (envelope shape).
//
// agent.hello is used bidirectionally to carry the server challenge and the agent's
// proof-of-possession response (see Handshake); agent.welcome is the server's final
// accept. agent.heartbeat is reused for both the agent's liveness ping and the
// server's ack. agent.command / agent.command.result are the control-plane exception
// to "browser WS stays push-only" — allowlisted ops only. agent.event is the
// agent's outbox (buffered offline). agent.error reports protocol/auth failures.
const (
	TypeHello         = "agent.hello"
	TypeWelcome       = "agent.welcome"
	TypeHeartbeat     = "agent.heartbeat"
	TypeHeartbeatAck  = "agent.heartbeat.ack"
	TypeCommand       = "agent.command"
	TypeCommandResult = "agent.command.result"
	TypeEvent         = "agent.event"
	TypeError         = "agent.error"
)

// MaxEnvelopeBytes bounds a single frame to guard against memory abuse from a
// misbehaving or hostile peer on either side of the connection.
const MaxEnvelopeBytes = 64 * 1024

// Envelope is the canonical agent↔mgt WebSocket payload (shape: type/topic/payload/ts).
type Envelope struct {
	Type    string         `json:"type"`
	Topic   string         `json:"topic"`
	Payload map[string]any `json:"payload,omitempty"`
	TS      time.Time      `json:"ts"`
}

// NewEnvelope builds an envelope with a UTC timestamp and a non-nil payload map.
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

// WithPayload rebuilds the envelope's Payload from v (via a JSON round trip) so
// typed payload structs (HelloPayload, CommandPayload, ...) can be attached without
// hand-rolling map[string]any literals at every call site.
func (e Envelope) WithPayload(v any) (Envelope, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return e, fmt.Errorf("agentproto: marshal payload: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return e, fmt.Errorf("agentproto: unmarshal payload: %w", err)
	}
	e.Payload = m
	return e, nil
}

// DecodePayload unmarshals the envelope's Payload map into a typed struct.
func DecodePayload[T any](e Envelope) (T, error) {
	var out T
	data, err := json.Marshal(e.Payload)
	if err != nil {
		return out, fmt.Errorf("agentproto: marshal payload: %w", err)
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("agentproto: unmarshal payload: %w", err)
	}
	return out, nil
}

// Encode serializes an envelope to JSON, enforcing MaxEnvelopeBytes.
func Encode(e Envelope) ([]byte, error) {
	data, err := json.Marshal(e)
	if err != nil {
		return nil, fmt.Errorf("agentproto: encode: %w", err)
	}
	if len(data) > MaxEnvelopeBytes {
		return nil, fmt.Errorf("agentproto: encode: envelope exceeds %d bytes (got %d)", MaxEnvelopeBytes, len(data))
	}
	return data, nil
}

// Decode parses JSON into an envelope, enforcing MaxEnvelopeBytes and requiring a
// non-empty Type (topic/payload/ts are optional at the wire level).
func Decode(data []byte) (Envelope, error) {
	if len(data) > MaxEnvelopeBytes {
		return Envelope{}, fmt.Errorf("agentproto: decode: envelope exceeds %d bytes (got %d)", MaxEnvelopeBytes, len(data))
	}
	var e Envelope
	if err := json.Unmarshal(data, &e); err != nil {
		return Envelope{}, fmt.Errorf("agentproto: decode: %w", err)
	}
	if e.Type == "" {
		return Envelope{}, fmt.Errorf("agentproto: decode: missing type")
	}
	return e, nil
}
