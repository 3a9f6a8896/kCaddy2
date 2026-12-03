package agentws

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/3a9f6a8896/kcaddy2/app/services/agents"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/google/uuid"
)

// DefaultMaxConnsPerAgent bounds concurrent live connections for a single agent
// identity so a leaked/duplicated token cannot fan out unbounded sessions.
const DefaultMaxConnsPerAgent = 1

// knownAgent is a registry-side credential record: hash only, never the raw token
// . The spine ships a small in-memory set seeded from a bootstrap env
// token; the real `agents` table (token_id FK, no raw token) lands in a later change.
type knownAgent struct {
	id        string
	name      string
	tokenHash string
}

// AgentRegistry tracks known agent credentials and live connections. It is a
// distinct type from ws.Hub — no shared subs/conns maps, no Default() singleton,
// no session-cookie helpers.
type AgentRegistry struct {
	pepper string
	log    *slog.Logger

	mu          sync.RWMutex
	agents      map[string]knownAgent // by agent id
	conns       map[string]map[*AgentConn]struct{}
	maxPerAgent int
}

// NewRegistry constructs an empty registry. pepper is the HMAC key used to hash
// (and later verify) per-agent tokens — never log it, never persist it alongside
// the hash.
func NewRegistry(pepper string) *AgentRegistry {
	return &AgentRegistry{
		pepper:      pepper,
		log:         slog.Default(),
		agents:      make(map[string]knownAgent),
		conns:       make(map[string]map[*AgentConn]struct{}),
		maxPerAgent: DefaultMaxConnsPerAgent,
	}
}

// SetLogger attaches structured logging.
func (r *AgentRegistry) SetLogger(log *slog.Logger) {
	if log != nil {
		r.log = log
	}
}

// SetMaxConnsPerAgent overrides the per-agent connection cap (tests, ops tuning).
func (r *AgentRegistry) SetMaxConnsPerAgent(n int) {
	if n > 0 {
		r.mu.Lock()
		r.maxPerAgent = n
		r.mu.Unlock()
	}
}

// LoadCredentials replaces the in-memory credential map with rows from Postgres
// (hash only — never raw tokens). Called at mgt startup after migrations.
func (r *AgentRegistry) LoadCredentials(creds []agents.Credential) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.agents = make(map[string]knownAgent, len(creds))
	for _, c := range creds {
		r.agents[c.ID] = knownAgent{
			id:        c.ID,
			name:      c.Name,
			tokenHash: c.TokenHash,
		}
	}
}

// RegisterBootstrapAgent seeds one agent identity with a hashed token. Intended
// for the skeleton single-bootstrap-token flow (KCADDY_AGENT_BOOTSTRAP_TOKEN);
// prefers Postgres enrollment but keeps env bootstrap for dev.
func (r *AgentRegistry) RegisterBootstrapAgent(name, rawToken string) (agentID string, err error) {
	if rawToken == "" {
		return "", fmt.Errorf("agentws: bootstrap token must not be empty")
	}
	id := uuid.New().String()
	r.mu.Lock()
	r.agents[id] = knownAgent{
		id:        id,
		name:      name,
		tokenHash: agentproto.HashToken(rawToken, r.pepper),
	}
	r.mu.Unlock()
	return id, nil
}

// Authenticate verifies a presented bearer token against known agent hashes and
// returns the matched agent id. It never returns or logs the raw token.
func (r *AgentRegistry) Authenticate(presented string) (agentID string, ok bool) {
	if presented == "" {
		return "", false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for id, agent := range r.agents {
		if agentproto.VerifyTokenHash(presented, r.pepper, agent.tokenHash) {
			return id, true
		}
	}
	return "", false
}

// KnownAgentCount reports how many agent identities are registered (tests/ops).
func (r *AgentRegistry) KnownAgentCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.agents)
}

// ErrTooManyConns is returned when an agent identity is already at its connection cap.
var ErrTooManyConns = fmt.Errorf("agentws: agent already at max connections")

// register adds a connection, enforcing the per-agent connection cap.
func (r *AgentRegistry) register(c *AgentConn) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	set := r.conns[c.agentID]
	if len(set) >= r.maxPerAgent {
		return ErrTooManyConns
	}
	if set == nil {
		set = make(map[*AgentConn]struct{})
		r.conns[c.agentID] = set
	}
	set[c] = struct{}{}
	return nil
}

// unregister removes a connection.
func (r *AgentRegistry) unregister(c *AgentConn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	set := r.conns[c.agentID]
	delete(set, c)
	if len(set) == 0 {
		delete(r.conns, c.agentID)
	}
}

// ConnCount returns the number of live connections for agentID (tests).
func (r *AgentRegistry) ConnCount(agentID string) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.conns[agentID])
}

// Conns returns a snapshot of live connections for agentID.
func (r *AgentRegistry) Conns(agentID string) []*AgentConn {
	r.mu.RLock()
	defer r.mu.RUnlock()
	set := r.conns[agentID]
	out := make([]*AgentConn, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	return out
}

// SendCommand validates op against the allowlist and pushes an agent.command
// envelope to every live connection for agentID. Returns the generated command id.
// An unknown op is rejected before anything is sent — the command-plane exception
// to push-only browser WS still requires an explicit allowlist.
func (r *AgentRegistry) SendCommand(ctx context.Context, agentID, op string, args map[string]any) (string, error) {
	if !agentproto.IsAllowedOp(op) {
		audit.Record(ctx, audit.Entry{
			Category:      "agents",
			Type:          "agent.command.rejected",
			Severity:      "warn",
			Authenticated: true,
			Payload:       map[string]any{"agent_id": agentID, "op": op},
		})
		return "", fmt.Errorf("agentws: op %q is not allowlisted", op)
	}
	conns := r.Conns(agentID)
	if len(conns) == 0 {
		return "", fmt.Errorf("agentws: agent %q has no live connection", agentID)
	}

	cmdID := uuid.New().String()
	env, err := agentproto.NewEnvelope(agentproto.TypeCommand, "control", nil).WithPayload(agentproto.CommandPayload{
		CommandID: cmdID,
		Op:        op,
		Args:      args,
	})
	if err != nil {
		return "", err
	}

	var lastErr error
	for _, c := range conns {
		if err := c.Send(ctx, env); err != nil {
			lastErr = err
			if r.log != nil {
				r.log.Warn("agentws: command send failed", "agent_id", agentID, "op", op, "error", err)
			}
		}
	}
	return cmdID, lastErr
}
