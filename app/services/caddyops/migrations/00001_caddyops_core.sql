-- +goose Up
-- Caddy daemon ops SQLite. Soft-delete via deleted_at.
-- No secrets / no YAML bodies — paths and hashes only.

CREATE TABLE IF NOT EXISTS daemon_instances (
    id          TEXT PRIMARY KEY NOT NULL,
    started_at  TIMESTAMP NOT NULL,
    config_path TEXT NOT NULL,
    caddy_pid   INTEGER NOT NULL DEFAULT 0,
    hostname    TEXT,
    version     TEXT,
    updated_at  TIMESTAMP NOT NULL,
    deleted_at  TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_daemon_instances_deleted_at ON daemon_instances(deleted_at);

CREATE TABLE IF NOT EXISTS build_runs (
    id          TEXT PRIMARY KEY NOT NULL,
    daemon_id   TEXT NOT NULL,
    started_at  TIMESTAMP NOT NULL,
    config_hash TEXT,
    ok          INTEGER NOT NULL DEFAULT 0,
    force       INTEGER NOT NULL DEFAULT 0,
    issue_count INTEGER NOT NULL DEFAULT 0,
    finished_at TIMESTAMP,
    output_root TEXT,
    deleted_at  TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_build_runs_daemon_id ON build_runs(daemon_id);
CREATE INDEX IF NOT EXISTS idx_build_runs_deleted_at ON build_runs(deleted_at);

CREATE TABLE IF NOT EXISTS reload_events (
    id          TEXT PRIMARY KEY NOT NULL,
    at          TIMESTAMP NOT NULL,
    ok          INTEGER NOT NULL DEFAULT 0,
    error_text  TEXT,
    config_hash TEXT,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    trigger     TEXT,
    rebuilt     INTEGER NOT NULL DEFAULT 0,
    skipped     INTEGER NOT NULL DEFAULT 0,
    request_id  TEXT,
    deleted_at  TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_reload_events_at ON reload_events(at);
CREATE INDEX IF NOT EXISTS idx_reload_events_deleted_at ON reload_events(deleted_at);

CREATE TABLE IF NOT EXISTS control_audits (
    id         TEXT PRIMARY KEY NOT NULL,
    at         TIMESTAMP NOT NULL,
    op         TEXT NOT NULL,
    peer_uid   INTEGER,
    result     TEXT,
    detail     TEXT,
    deleted_at TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_control_audits_at ON control_audits(at);
CREATE INDEX IF NOT EXISTS idx_control_audits_deleted_at ON control_audits(deleted_at);

CREATE TABLE IF NOT EXISTS effective_config_snapshots (
    id          TEXT PRIMARY KEY NOT NULL,
    daemon_id   TEXT NOT NULL,
    taken_at    TIMESTAMP NOT NULL,
    sha256      TEXT NOT NULL,
    size_bytes  INTEGER NOT NULL DEFAULT 0,
    storage_ref TEXT,
    deleted_at  TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_effective_config_snapshots_daemon_id ON effective_config_snapshots(daemon_id);
CREATE INDEX IF NOT EXISTS idx_effective_config_snapshots_deleted_at ON effective_config_snapshots(deleted_at);

-- +goose Down
DROP TABLE IF EXISTS effective_config_snapshots;
DROP TABLE IF EXISTS control_audits;
DROP TABLE IF EXISTS reload_events;
DROP TABLE IF EXISTS build_runs;
DROP TABLE IF EXISTS daemon_instances;
