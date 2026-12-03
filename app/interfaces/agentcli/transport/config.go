// Package transport is the kcaddyd outbound client for the agent egress WebSocket
// : dials KCADDY_MGT_URL, reconnects with exponential backoff+jitter,
// and runs the inbox (heartbeat ack / command) and outbox (event) loops.
//
// Depguard (agentcli-no-server): this package may import contract+platform
// only. Durable outbox persistence is wired via platform/agentoutbox.Store from
// agentcli/run at daemon startup.
package transport

import (
	"os"
	"time"
)

// Config configures one outbound connection to kcaddy-mgt.
type Config struct {
	// MgtURL is the agents WS endpoint, e.g. "wss://mgt.example/api/v1/agents/ws".
	MgtURL string
	// Token is the raw per-agent bearer token. Never logged.
	Token string
	// AgentID is optional — the server resolves identity from the token; AgentID,
	// if set, is asserted to match in the hello response as a sanity check.
	AgentID      string
	Version      string
	Capabilities []string

	// DialTimeout bounds a single connection attempt.
	DialTimeout time.Duration
	// HelloTimeout bounds the challenge-response handshake.
	HelloTimeout time.Duration
	// OutboxBuffer bounds the in-memory outbox wake channel when a durable store
	// is configured (events themselves live in SQLite).
	OutboxBuffer int
	// OutboxPollInterval is how often the outbox loop scans SQLite for pending rows.
	OutboxPollInterval time.Duration
}

// DefaultDialTimeout bounds a single dial attempt before treating it as failed.
const DefaultDialTimeout = 10 * time.Second

// DefaultHelloTimeout bounds the client's wait for challenge/welcome frames.
const DefaultHelloTimeout = 5 * time.Second

// DefaultOutboxBuffer is the in-memory wake channel depth for durable outbox mode.
const DefaultOutboxBuffer = 256

// DefaultOutboxPollInterval is the ticker interval for flushing SQLite event_outbox.
const DefaultOutboxPollInterval = time.Second

// DefaultHeartbeatInterval is used until the server's agent.welcome overrides it.
const DefaultHeartbeatInterval = 30 * time.Second

// WithDefaults fills zero-value fields with package defaults.
func (c Config) WithDefaults() Config {
	if c.DialTimeout <= 0 {
		c.DialTimeout = DefaultDialTimeout
	}
	if c.HelloTimeout <= 0 {
		c.HelloTimeout = DefaultHelloTimeout
	}
	if c.OutboxBuffer <= 0 {
		c.OutboxBuffer = DefaultOutboxBuffer
	}
	if c.OutboxPollInterval <= 0 {
		c.OutboxPollInterval = DefaultOutboxPollInterval
	}
	if c.Version == "" {
		c.Version = "dev"
	}
	return c
}

// ConfigFromEnv reads KCADDY_MGT_URL / KCADDY_AGENT_TOKEN / KCADDY_AGENT_ID.
// ok is false when the transport is not configured to run (URL or token unset) —
// callers should treat that as "phone-home disabled", not an error.
func ConfigFromEnv() (cfg Config, ok bool) {
	url := os.Getenv("KCADDY_MGT_URL")
	token := os.Getenv("KCADDY_AGENT_TOKEN")
	if url == "" || token == "" {
		return Config{}, false
	}
	return Config{
		MgtURL:  url,
		Token:   token,
		AgentID: os.Getenv("KCADDY_AGENT_ID"),
	}.WithDefaults(), true
}
