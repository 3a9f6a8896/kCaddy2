-- +goose Up
-- Portable agents schema (parity with pg/00014_agents.sql for store tests).

CREATE TABLE IF NOT EXISTS agents (
    id                  TEXT NOT NULL PRIMARY KEY,
    name                TEXT NOT NULL,
    token_id            TEXT NOT NULL,
    token_hash          TEXT NOT NULL,
    version             TEXT,
    capabilities        TEXT,
    status              TEXT NOT NULL DEFAULT 'offline',
    remote_addr         TEXT,
    hostname            TEXT,
    connected_at        TEXT,
    last_heartbeat_at   TEXT,
    session_id          TEXT,
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    deleted_at          TEXT
);

CREATE INDEX IF NOT EXISTS idx_agents_token_hash ON agents(token_hash);

CREATE TABLE IF NOT EXISTS agent_commands (
    id            TEXT NOT NULL PRIMARY KEY,
    agent_id      TEXT NOT NULL REFERENCES agents(id),
    op            TEXT NOT NULL,
    payload       TEXT,
    status        TEXT NOT NULL DEFAULT 'pending',
    result        TEXT,
    created_at    TEXT NOT NULL,
    completed_at  TEXT,
    deleted_at    TEXT
);

CREATE INDEX IF NOT EXISTS idx_agent_commands_agent_id ON agent_commands(agent_id);

-- +goose Down
DROP TABLE IF EXISTS agent_commands;
DROP TABLE IF EXISTS agents;
