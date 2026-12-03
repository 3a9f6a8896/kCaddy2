package agentproto

// AllowedCommandOps is the fixed op allowlist for the agent-command control-plane
// exception (spine). Grow this list only via a plan/decision update
// never accept an arbitrary op string from either side of the connection.
var AllowedCommandOps = map[string]struct{}{
	"noop": {},
	"ping": {},
}

// IsAllowedOp reports whether op is on the command allowlist.
func IsAllowedOp(op string) bool {
	_, ok := AllowedCommandOps[op]
	return ok
}
