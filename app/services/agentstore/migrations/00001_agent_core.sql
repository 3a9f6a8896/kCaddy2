-- +goose Up
-- Agent-local SQLite schema. Soft-delete / delivered_at
-- only — kcaddyd never issues a hard DELETE against these tables; rows are
-- retained and their status flipped (delivered_at, deleted_at) instead.

CREATE TABLE IF NOT EXISTS agent_state (
    key        TEXT NOT NULL PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TIMESTAMP NOT NULL
);

CREATE TABLE IF NOT EXISTS event_outbox (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    kind            TEXT NOT NULL,
    payload         TEXT NOT NULL,
    created_at      TIMESTAMP NOT NULL,
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMP NOT NULL,
    delivered_at    TIMESTAMP,
    last_error      TEXT
);

CREATE INDEX IF NOT EXISTS idx_event_outbox_pending
    ON event_outbox(next_attempt_at) WHERE delivered_at IS NULL;

-- Skeleton for the local log index (master-logger cursor, no full weblog PII
-- until that plan lands) — source/summary/payload only.
CREATE TABLE IF NOT EXISTS local_log_index (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    source      TEXT NOT NULL,
    occurred_at TIMESTAMP NOT NULL,
    summary     TEXT NOT NULL,
    payload     TEXT NOT NULL,
    cursor      TEXT,
    deleted_at  TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_local_log_index_occurred_at ON local_log_index(occurred_at);

-- +goose Down
DROP TABLE IF EXISTS local_log_index;
DROP TABLE IF EXISTS event_outbox;
DROP TABLE IF EXISTS agent_state;
