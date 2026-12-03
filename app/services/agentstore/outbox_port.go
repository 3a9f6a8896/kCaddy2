package agentstore

import "github.com/3a9f6a8896/kcaddy2/app/platform/agentoutbox"

// Store satisfies the transport-facing durable outbox port.
var _ agentoutbox.Store = (*Store)(nil)
