-- +goose Up
-- Management-side agent registry. Token hash only — no raw token
-- column. Soft-delete via deleted_at; rows are never hard-deleted.

CREATE TABLE IF NOT EXISTS agents (
    id                  UUID PRIMARY KEY,
    name                TEXT NOT NULL,
    token_id            TEXT NOT NULL,
    token_hash          TEXT NOT NULL,
    version             TEXT,
    capabilities        TEXT,
    status              TEXT NOT NULL DEFAULT 'offline',
    remote_addr         TEXT,
    hostname            TEXT,
    connected_at        TIMESTAMPTZ,
    last_heartbeat_at   TIMESTAMPTZ,
    session_id          TEXT,
    created_at          TIMESTAMPTZ NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL,
    deleted_at          TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_agents_token_hash ON agents(token_hash) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS agent_commands (
    id            UUID PRIMARY KEY,
    agent_id      UUID NOT NULL REFERENCES agents(id),
    op            TEXT NOT NULL,
    payload       TEXT,
    status        TEXT NOT NULL DEFAULT 'pending',
    result        TEXT,
    created_at    TIMESTAMPTZ NOT NULL,
    completed_at  TIMESTAMPTZ,
    deleted_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_agent_commands_agent_id ON agent_commands(agent_id) WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS agent_commands;
DROP TABLE IF EXISTS agents;
