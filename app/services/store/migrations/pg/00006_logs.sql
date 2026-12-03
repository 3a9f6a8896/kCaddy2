-- +goose Up
-- Portable: uuid→TEXT, jsonb→TEXT, timestamptz→TEXT, boolean→INTEGER.
-- events is append-only (P5 from red-team: no UPDATE/DELETE on events table).

CREATE TABLE IF NOT EXISTS events (
    id            TEXT NOT NULL PRIMARY KEY,
    type          TEXT,
    category      TEXT NOT NULL,
    severity      TEXT,
    payload       TEXT,
    target        TEXT,
    authenticated INTEGER,
    occurred_at   TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS weblogs (
    id          TEXT NOT NULL PRIMARY KEY,
    method      TEXT NOT NULL,
    path        TEXT NOT NULL,
    status_code INTEGER,
    duration_ms INTEGER,
    ip          TEXT,
    occurred_at TIMESTAMPTZ NOT NULL,
    deleted_at  TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS webhooks (
    id             TEXT NOT NULL PRIMARY KEY,
    event_category TEXT NOT NULL,
    target_url     TEXT NOT NULL,
    active         INTEGER NOT NULL DEFAULT 1,
    secret_key     TEXT,
    created_at     TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    deleted_at     TIMESTAMPTZ
);

-- +goose Down

DROP TABLE IF EXISTS webhooks;
DROP TABLE IF EXISTS weblogs;
DROP TABLE IF EXISTS events;
