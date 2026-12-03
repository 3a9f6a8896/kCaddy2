package transport

import (
	"fmt"

	"github.com/3a9f6a8896/kcaddy2/app/platform/agentproto"
)

// CommandHandler executes an allowlisted command op and returns the result to send
// back to mgt. The default handler implements the spine allowlist (noop, ping);
// callers may override via WithCommandHandler for future ops.
type CommandHandler func(op string, args map[string]any) agentproto.CommandResultPayload

// defaultCommandHandler enforces the allowlist even though the server already
// validates ops before sending (agentws.AgentRegistry.SendCommand) — defense in
// depth against a compromised or buggy mgt peer.
func defaultCommandHandler(op string, args map[string]any) agentproto.CommandResultPayload {
	if !agentproto.IsAllowedOp(op) {
		return agentproto.CommandResultPayload{
			Status: agentproto.CommandResultRejected,
			Error:  fmt.Sprintf("op %q is not allowlisted", op),
		}
	}
	switch op {
	case "noop":
		return agentproto.CommandResultPayload{Status: agentproto.CommandResultOK}
	case "ping":
		return agentproto.CommandResultPayload{
			Status: agentproto.CommandResultOK,
			Result: map[string]any{"pong": true},
		}
	default:
		// Unreachable while AllowedCommandOps == {noop, ping}; guards future additions
		// to the allowlist that forget to add a case here.
		return agentproto.CommandResultPayload{
			Status: agentproto.CommandResultError,
			Error:  fmt.Sprintf("op %q is allowlisted but has no handler", op),
		}
	}
}
