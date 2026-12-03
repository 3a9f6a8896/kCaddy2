package agentws

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
	"github.com/3a9f6a8896/kcaddy2/app/services/audit"
	"github.com/coder/websocket"
	"github.com/google/uuid"
)

// HelloTimeout bounds how long the server waits for the agent's hello response
// after issuing the challenge, and for subsequent frames on an idle connection.
const HelloTimeout = 5 * time.Second

// DefaultHeartbeatIntervalSec is advertised to the agent in agent.welcome.
const DefaultHeartbeatIntervalSec = 30

// Default per-IP WS upgrade rate limit ( rate-limit upgrades per IP).
const (
	DefaultUpgradeRPS   = 5
	DefaultUpgradeBurst = 10
)

// Handler serves GET /api/v1/agents/ws upgrades. Deliberately does not embed or
// call into ws.Handler/ws.Hub — separate accept path, separate auth, separate
// connection bookkeeping (AgentRegistry).
type Handler struct {
	Registry             *AgentRegistry
	Log                  *slog.Logger
	HeartbeatIntervalSec int

	limiter *upgradeLimiter
}

// NewHandler constructs a Handler with default rate limiting and heartbeat interval.
func NewHandler(registry *AgentRegistry) *Handler {
	return &Handler{
		Registry:             registry,
		Log:                  slog.Default(),
		HeartbeatIntervalSec: DefaultHeartbeatIntervalSec,
		limiter:              newUpgradeLimiter(DefaultUpgradeRPS, DefaultUpgradeBurst),
	}
}

// SetRateLimit overrides the default per-IP upgrade rate limit.
func (h *Handler) SetRateLimit(rps float64, burst int) {
	h.limiter = newUpgradeLimiter(rps, burst)
}

// ServeHTTP authenticates, upgrades, runs the hello challenge-response, then the
// agent's read loop until disconnect.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !h.limiter.allow(ip) {
		http.Error(w, "too many upgrade attempts", http.StatusTooManyRequests)
		return
	}

	if !originAllowed(r) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}

	bearer := BearerFromRequest(r)
	if bearer == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	agentID, ok := h.Registry.Authenticate(bearer)
	if !ok {
		audit.Record(r.Context(), audit.Entry{
			Category:      "agents",
			Type:          "agent.auth.failed",
			Severity:      "warn",
			Authenticated: false,
			Payload:       map[string]any{"remote_ip": ip},
		})
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{})
	if err != nil {
		return
	}

	ac := newAgentConn(conn, agentID, uuid.New().String(), r.RemoteAddr)

	if err := h.Registry.register(ac); err != nil {
		_ = ac.Close(websocket.StatusPolicyViolation, "too many connections")
		return
	}
	defer h.Registry.unregister(ac)

	// bearer is held only in this request's local scope to compute the hello
	// proof (see agentproto.ComputeProof) — never stored on the registry or logged.
	if err := h.handshake(r.Context(), ac, bearer); err != nil {
		if h.Log != nil {
			h.Log.Warn("agentws: handshake failed", "agent_id", agentID, "error", err)
		}
		audit.Record(r.Context(), audit.Entry{
			Category:      "agents",
			Type:          "agent.hello.failed",
			Severity:      "warn",
			Authenticated: true,
			Payload:       map[string]any{"agent_id": agentID},
		})
		_ = ac.Close(websocket.StatusPolicyViolation, "handshake failed")
		return
	}

	h.readLoop(r.Context(), ac)
}

// handshake runs the agent.hello challenge-response and sends agent.welcome on success.
func (h *Handler) handshake(ctx context.Context, c *AgentConn, bearer string) error {
	challenge, err := agentproto.GenerateChallenge()
	if err != nil {
		return err
	}

	challengeEnv, err := agentproto.NewEnvelope(agentproto.TypeHello, "control", nil).
		WithPayload(agentproto.HelloChallengePayload{Challenge: challenge})
	if err != nil {
		return err
	}
	if err := c.Send(ctx, challengeEnv); err != nil {
		return fmt.Errorf("agentws: send challenge: %w", err)
	}

	helloCtx, cancel := context.WithTimeout(ctx, HelloTimeout)
	defer cancel()
	resp, err := c.Recv(helloCtx)
	if err != nil {
		return fmt.Errorf("agentws: recv hello response: %w", err)
	}
	if resp.Type != agentproto.TypeHello {
		return fmt.Errorf("agentws: expected %q, got %q", agentproto.TypeHello, resp.Type)
	}

	reply, err := agentproto.DecodePayload[agentproto.HelloResponsePayload](resp)
	if err != nil {
		return fmt.Errorf("agentws: decode hello response: %w", err)
	}
	if reply.Challenge != challenge {
		return fmt.Errorf("agentws: challenge mismatch")
	}
	if !agentproto.VerifyProof(bearer, challenge, reply.Proof) {
		return fmt.Errorf("agentws: proof verification failed")
	}
	if reply.AgentID != "" && reply.AgentID != c.agentID {
		return fmt.Errorf("agentws: agent_id mismatch")
	}

	c.setIdentity(reply.Version, reply.Capabilities)

	welcomeEnv, err := agentproto.NewEnvelope(agentproto.TypeWelcome, "control", nil).
		WithPayload(agentproto.WelcomePayload{
			SessionID:            c.sessionID,
			HeartbeatIntervalSec: h.HeartbeatIntervalSec,
		})
	if err != nil {
		return err
	}
	if err := c.Send(ctx, welcomeEnv); err != nil {
		return fmt.Errorf("agentws: send welcome: %w", err)
	}
	return nil
}

// readLoop dispatches frames from an established connection until disconnect.
func (h *Handler) readLoop(ctx context.Context, c *AgentConn) {
	for {
		env, err := c.Recv(ctx)
		if err != nil {
			return
		}

		switch env.Type {
		case agentproto.TypeHeartbeat:
			c.touchHeartbeat(time.Now().UTC())
			ack := agentproto.NewEnvelope(agentproto.TypeHeartbeatAck, "control", nil)
			_ = c.Send(ctx, ack)
		case agentproto.TypeEvent, agentproto.TypeCommandResult:
			// Skeleton: acknowledged and logged; durable outbox storage lands in a later change.
			if h.Log != nil {
				h.Log.Info("agentws: received", "agent_id", c.agentID, "type", env.Type)
			}
		default:
			errEnv, buildErr := agentproto.NewEnvelope(agentproto.TypeError, "control", nil).
				WithPayload(agentproto.ErrorPayload{
					Code:    "unsupported_type",
					Message: fmt.Sprintf("unsupported envelope type %q", env.Type),
				})
			if buildErr == nil {
				_ = c.Send(ctx, errEnv)
			}
			audit.Record(ctx, audit.Entry{
				Category:      "agents",
				Type:          "agent.protocol.unsupported_type",
				Severity:      "warn",
				Authenticated: true,
				Payload:       map[string]any{"agent_id": c.agentID, "type": env.Type},
			})
		}
	}
}
