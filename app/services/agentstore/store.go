package agentstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// RetryBackoff is the fixed delay before a failed outbox event is retried.
const RetryBackoff = 30 * time.Second

// EnqueueEvent inserts a pending event_outbox row and returns its id. Rows
// are never deleted — delivery status is tracked via delivered_at.
func (s *Store) EnqueueEvent(ctx context.Context, kind string, payload map[string]any) (int64, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("agentstore: marshal event payload: %w", err)
	}
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO event_outbox (kind, payload, created_at, attempts, next_attempt_at) VALUES (?, ?, ?, 0, ?)`,
		kind, string(data), now, now,
	)
	if err != nil {
		return 0, fmt.Errorf("agentstore: enqueue event: %w", err)
	}
	return res.LastInsertId()
}

// NextPendingEvent returns the oldest undelivered event whose next_attempt_at
// has elapsed. ok is false (with a nil error) when nothing is ready to send.
func (s *Store) NextPendingEvent(ctx context.Context) (id int64, kind string, payload map[string]any, ok bool, err error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, kind, payload FROM event_outbox
		 WHERE delivered_at IS NULL AND next_attempt_at <= ?
		 ORDER BY next_attempt_at ASC, id ASC LIMIT 1`,
		time.Now().UTC(),
	)

	var rawPayload string
	if scanErr := row.Scan(&id, &kind, &rawPayload); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return 0, "", nil, false, nil
		}
		return 0, "", nil, false, fmt.Errorf("agentstore: next pending event: %w", scanErr)
	}

	if rawPayload != "" {
		if jsonErr := json.Unmarshal([]byte(rawPayload), &payload); jsonErr != nil {
			return 0, "", nil, false, fmt.Errorf("agentstore: unmarshal event payload: %w", jsonErr)
		}
	}
	return id, kind, payload, true, nil
}

// MarkDelivered flips delivered_at — an append-only status change; the row
// and its payload are retained for audit, never deleted.
func (s *Store) MarkDelivered(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE event_outbox SET delivered_at = ? WHERE id = ?`,
		time.Now().UTC(), id,
	); err != nil {
		return fmt.Errorf("agentstore: mark delivered: %w", err)
	}
	return nil
}

// MarkFailed increments attempts, records the error, and schedules the next
// retry — it never deletes or drops the row.
func (s *Store) MarkFailed(ctx context.Context, id int64, errMsg string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE event_outbox SET attempts = attempts + 1, last_error = ?, next_attempt_at = ? WHERE id = ?`,
		errMsg, time.Now().UTC().Add(RetryBackoff), id,
	); err != nil {
		return fmt.Errorf("agentstore: mark failed: %w", err)
	}
	return nil
}

// SetState upserts a key/value pair in agent_state.
func (s *Store) SetState(ctx context.Context, key, value string) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO agent_state (key, value, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, time.Now().UTC(),
	); err != nil {
		return fmt.Errorf("agentstore: set state: %w", err)
	}
	return nil
}

// GetState reads a key from agent_state. ok is false (with a nil error) when
// the key has never been set.
func (s *Store) GetState(ctx context.Context, key string) (value string, ok bool, err error) {
	row := s.db.QueryRowContext(ctx, `SELECT value FROM agent_state WHERE key = ?`, key)
	if scanErr := row.Scan(&value); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("agentstore: get state: %w", scanErr)
	}
	return value, true, nil
}

// AppendLogIndex inserts a local_log_index row and returns its id. This is a
// skeleton for the master-logger cursor — no full weblog PII lands here until
// that plan is built.
func (s *Store) AppendLogIndex(ctx context.Context, source, summary string, payload map[string]any, cursor string) (int64, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("agentstore: marshal log payload: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO local_log_index (source, occurred_at, summary, payload, cursor) VALUES (?, ?, ?, ?, ?)`,
		source, time.Now().UTC(), summary, string(data), cursor,
	)
	if err != nil {
		return 0, fmt.Errorf("agentstore: append log index: %w", err)
	}
	return res.LastInsertId()
}

// SoftDeleteLogIndex marks a local_log_index row deleted without removing it
// (hard rule: soft delete only).
func (s *Store) SoftDeleteLogIndex(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE local_log_index SET deleted_at = ? WHERE id = ?`,
		time.Now().UTC(), id,
	); err != nil {
		return fmt.Errorf("agentstore: soft delete log index: %w", err)
	}
	return nil
}
