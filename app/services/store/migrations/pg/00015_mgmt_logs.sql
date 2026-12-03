-- +goose Up
-- Global Logger rows for authless mgmt Console. Append-only soft-delete.

CREATE TABLE IF NOT EXISTS mgmt_logs (
    id              UUID PRIMARY KEY,
    method          TEXT NOT NULL,
    path            TEXT NOT NULL,
    querystring     TEXT NOT NULL DEFAULT '',
    user_agent      TEXT NOT NULL DEFAULT '',
    remote_ip       TEXT NOT NULL DEFAULT '',
    referrer        TEXT NOT NULL DEFAULT '',
    header_count    INTEGER NOT NULL DEFAULT 0,
    ja4             TEXT NOT NULL DEFAULT '',
    site            TEXT,
    site_group      TEXT,
    status_code     INTEGER,
    duration_ms     INTEGER,
    headers_sample  JSONB,
    tags            TEXT[] NOT NULL DEFAULT '{}',
    request_id      TEXT,
    bytes_in        BIGINT,
    bytes_out       BIGINT,
    tls_version     TEXT,
    host            TEXT,
    occurred_at     TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    deleted_at      TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_mgmt_logs_occurred_at ON mgmt_logs(occurred_at DESC) WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS mgmt_logs;
