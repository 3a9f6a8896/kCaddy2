-- +goose Up
-- Per-site JSONL tailer cursors (Postgres). Advanced in the same transaction as
-- signature upserts. Identifiers and timestamps are assigned in Go.

CREATE TABLE IF NOT EXISTS signature_tail_cursors (
    site         TEXT PRIMARY KEY,
    inode        BIGINT NOT NULL DEFAULT 0,
    byte_offset  BIGINT NOT NULL DEFAULT 0,
    last_line_at TIMESTAMPTZ,
    updated_at   TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS signature_tail_cursors;
