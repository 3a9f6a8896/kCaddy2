// Package agentws is the mgt-side registry for the egress agent WebSocket.
//
// It is deliberately disjoint from app/interfaces/http/ws: AgentConn/AgentRegistry
// share no types, no Default()/process-wide singleton, and no session-cookie or
// browser-bearer helpers with the browser Hub. Agents authenticate with a per-agent
// hashed token via Authorization: Bearer only (never cookies, never
// Sec-WebSocket-Protocol) — see bearer.go.
package agentws

import (
	"context"
	"sync"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/coder/websocket"
)

// AgentConn wraps one authenticated agent's WebSocket connection. Distinct type from
// ws.Conn — no shared fields, no shared topic map, no shared registry singleton.
type AgentConn struct {
	ws          *websocket.Conn
	agentID     string
	sessionID   string
	remoteAddr  string
	connectedAt time.Time

	mu              sync.Mutex
	writeMu         sync.Mutex
	lastHeartbeatAt time.Time
	version         string
	capabilities    []string
}

func newAgentConn(ws *websocket.Conn, agentID, sessionID, remoteAddr string) *AgentConn {
	now := time.Now().UTC()
	return &AgentConn{
		ws:              ws,
		agentID:         agentID,
		sessionID:       sessionID,
		remoteAddr:      remoteAddr,
		connectedAt:     now,
		lastHeartbeatAt: now,
	}
}

// AgentID returns the authenticated agent identity for this connection.
func (c *AgentConn) AgentID() string { return c.agentID }

// SessionID returns the server-assigned session id for this connection.
func (c *AgentConn) SessionID() string { return c.sessionID }

// Send serializes and writes an envelope. Safe for concurrent use.
func (c *AgentConn) Send(ctx context.Context, env agentproto.Envelope) error {
	data, err := agentproto.Encode(env)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.ws.Write(ctx, websocket.MessageText, data)
}

// Recv blocks for the next envelope from the agent.
func (c *AgentConn) Recv(ctx context.Context) (agentproto.Envelope, error) {
	_, data, err := c.ws.Read(ctx)
	if err != nil {
		return agentproto.Envelope{}, err
	}
	return agentproto.Decode(data)
}

// Close closes the underlying WebSocket.
func (c *AgentConn) Close(code websocket.StatusCode, reason string) error {
	return c.ws.Close(code, reason)
}

// touchHeartbeat records the most recent heartbeat time.
func (c *AgentConn) touchHeartbeat(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastHeartbeatAt = at
}

// LastHeartbeatAt returns the last recorded heartbeat time.
func (c *AgentConn) LastHeartbeatAt() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastHeartbeatAt
}

func (c *AgentConn) setIdentity(version string, capabilities []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.version = version
	c.capabilities = capabilities
}
