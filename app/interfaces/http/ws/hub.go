package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/3a9f6a8896/kcaddy2/app/platform/token"
	"github.com/coder/websocket"
)

// Hub routes envelopes to subscribed connections by topic.
type Hub struct {
	mu    sync.RWMutex
	subs  map[string]map[*Conn]struct{}
	conns map[*Conn]map[string]struct{}
	log   *slog.Logger
}

// Conn wraps a WebSocket with hub bookkeeping.
type Conn struct {
	ws        *websocket.Conn
	hub       *Hub
	sessionID string
	token     string
}

// NewHub constructs an empty hub.
func NewHub() *Hub {
	return &Hub{
		subs:  make(map[string]map[*Conn]struct{}),
		conns: make(map[*Conn]map[string]struct{}),
		log:   slog.Default(),
	}
}

var defaultHub = NewHub()

// Default returns the process-wide hub.
func Default() *Hub {
	return defaultHub
}

// SetLogger attaches structured logging for publish failures.
func (h *Hub) SetLogger(log *slog.Logger) {
	if log != nil {
		h.log = log
	}
}

// Register adds a connection subscribed to initial topics.
func (h *Hub) Register(c *Conn, topics ...string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.conns[c] = make(map[string]struct{})
	for _, t := range topics {
		h.subscribeLocked(c, t)
	}
}

// Unregister removes a connection.
func (h *Hub) Unregister(c *Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for topic := range h.conns[c] {
		delete(h.subs[topic], c)
		if len(h.subs[topic]) == 0 {
			delete(h.subs, topic)
		}
	}
	delete(h.conns, c)
}

// Subscribe adds topic interest for a connection.
func (h *Hub) Subscribe(c *Conn, topic string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.subscribeLocked(c, topic)
}

func (h *Hub) subscribeLocked(c *Conn, topic string) {
	if h.subs[topic] == nil {
		h.subs[topic] = make(map[*Conn]struct{})
	}
	h.subs[topic][c] = struct{}{}
	h.conns[c][topic] = struct{}{}
}

func (h *Hub) writeConn(c *Conn, data []byte) {
	ctx := context.Background()
	if err := c.ws.Write(ctx, websocket.MessageText, data); err != nil && h.log != nil {
		h.log.Warn("ws write failed", "session_id", c.sessionID, "error", err)
	}
}

// Publish sends an envelope to all subscribers of topic.
func (h *Hub) Publish(topic string, env Envelope) {
	data, err := json.Marshal(env)
	if err != nil {
		if h.log != nil {
			h.log.Warn("ws marshal failed", "topic", topic, "type", env.Type, "error", err)
		}
		return
	}

	h.mu.RLock()
	targets := make([]*Conn, 0, len(h.subs[topic]))
	for c := range h.subs[topic] {
		targets = append(targets, c)
	}
	h.mu.RUnlock()

	for _, c := range targets {
		h.writeConn(c, data)
	}
}

// PublishToSession sends to connections for the session (JWT sid preferred, token fallback).
func (h *Hub) PublishToSession(sessionToken, topic string, env Envelope) {
	data, err := json.Marshal(env)
	if err != nil {
		if h.log != nil {
			h.log.Warn("ws marshal failed", "topic", topic, "type", env.Type, "error", err)
		}
		return
	}

	targetSID := sessionIDFromAccessToken(sessionToken)

	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.conns {
		if !sessionConnMatches(c, sessionToken, targetSID) {
			continue
		}
		if _, ok := h.conns[c][topic]; ok || topic == "" {
			h.writeConn(c, data)
		}
	}
}

func sessionIDFromAccessToken(sessionToken string) string {
	_, sid, err := token.ParseAccessToken(sessionToken)
	if err != nil {
		return ""
	}
	return sid.String()
}

func sessionConnMatches(c *Conn, sessionToken, targetSID string) bool {
	if targetSID != "" && c.sessionID != "" {
		return c.sessionID == targetSID
	}
	return c.token == sessionToken
}

// BroadcastSessionRevoked notifies connections for the invalidated session.
//
// WS emit table:
//   - Emit: profile/admin revoke, password change on other sessions, admin password reset
//   - Do NOT emit: POST /auth/logout (voluntary sign-out)
func BroadcastSessionRevoked(sessionToken string) {
	Default().PublishToSession(sessionToken, "session", NewEnvelope(TypeSessionRevoked, "session", map[string]any{
		"reason": "session_invalidated",
	}))
}

// BroadcastRowAppend notifies table subscribers.
func BroadcastRowAppend(tableTopic string, rowID string) {
	Default().Publish(tableTopic, NewEnvelope(TypeRowAppend, tableTopic, map[string]any{"id": rowID}))
}

// BroadcastRowRemove notifies table subscribers of a removed row.
func BroadcastRowRemove(tableTopic string, rowID string) {
	Default().Publish(tableTopic, NewEnvelope(TypeRowRemove, tableTopic, map[string]any{"id": rowID}))
}

// BroadcastRecordPatch notifies subscribers that a record changed.
func BroadcastRecordPatch(topic string, recordID string) {
	Default().Publish(topic, NewEnvelope(TypeRecordPatch, topic, map[string]any{"id": recordID}))
}
