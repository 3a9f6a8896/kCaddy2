// Package agentoutbox defines the durable event queue port for kcaddyd.
// transport imports this interface only — the SQLite implementation lives in
// app/services/agentstore and is wired from agentcli at daemon startup.
package agentoutbox

import "context"

// Store persists agent.event payloads for offline flush. Rows are never hard-
// deleted; delivery status is tracked via delivered_at (see agentstore).
type Store interface {
	EnqueueEvent(ctx context.Context, kind string, payload map[string]any) (int64, error)
	NextPendingEvent(ctx context.Context) (id int64, kind string, payload map[string]any, ok bool, err error)
	MarkDelivered(ctx context.Context, id int64) error
	MarkFailed(ctx context.Context, id int64, errMsg string) error
}
