package agentproto

// HelloChallengePayload is the server→agent leg of the agent.hello handshake:
// a fresh, single-use nonce the agent must fold into its proof.
type HelloChallengePayload struct {
	Challenge string `json:"challenge"`
}

// HelloResponsePayload is the agent→server leg of the agent.hello handshake.
// Proof binds the presented bearer token to Challenge (see ComputeProof) so a
// captured hello frame cannot be replayed against a different connection.
type HelloResponsePayload struct {
	AgentID      string   `json:"agent_id"`
	Version      string   `json:"version,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	Challenge    string   `json:"challenge"`
	Proof        string   `json:"proof"`
}

// WelcomePayload is the server's final accept after a verified hello.
type WelcomePayload struct {
	SessionID            string `json:"session_id"`
	HeartbeatIntervalSec int    `json:"heartbeat_interval_sec"`
}

// HeartbeatPayload carries optional liveness metadata both directions.
type HeartbeatPayload struct {
	SentAt string `json:"sent_at,omitempty"`
}

// CommandPayload is a server→agent control-plane exception request.
// Op must be in AllowedCommandOps; Args is intentionally opaque/minimal for the spine.
type CommandPayload struct {
	CommandID string         `json:"command_id"`
	Op        string         `json:"op"`
	Args      map[string]any `json:"args,omitempty"`
}

// CommandResultStatus enumerates terminal states for a command result.
type CommandResultStatus string

const (
	CommandResultOK       CommandResultStatus = "ok"
	CommandResultError    CommandResultStatus = "error"
	CommandResultRejected CommandResultStatus = "rejected"
)

// CommandResultPayload is the agent→server reply to a command.
type CommandResultPayload struct {
	CommandID string              `json:"command_id"`
	Status    CommandResultStatus `json:"status"`
	Result    map[string]any      `json:"result,omitempty"`
	Error     string              `json:"error,omitempty"`
}

// EventPayload is a single agent→server outbox item (telemetry/event).
type EventPayload struct {
	Kind    string         `json:"kind"`
	Payload map[string]any `json:"payload,omitempty"`
}

// ErrorPayload reports a protocol-level failure (auth, malformed frame, disallowed op).
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
