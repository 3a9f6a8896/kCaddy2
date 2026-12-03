-- +goose Up
-- Portable: uuid→TEXT, bytea→TEXT(base64), jsonb→TEXT, timestamptz→TEXT, bigint→INTEGER.
-- credential_id and public_key stored as base64-encoded TEXT; aaguid likewise.

CREATE TABLE IF NOT EXISTS webauthn_credentials (
    id             TEXT NOT NULL PRIMARY KEY,
    user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    credential_id  TEXT NOT NULL,
    public_key     TEXT NOT NULL,
    sign_count     INTEGER NOT NULL DEFAULT 0,
    aaguid         TEXT,
    created_at     TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    deleted_at     TIMESTAMPTZ,
    UNIQUE (user_id, credential_id)
);

CREATE TABLE IF NOT EXISTS webauthn_sessions (
    id            TEXT NOT NULL PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL,
    session_data  TEXT NOT NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS webauthn_sessions_user_kind_idx
    ON webauthn_sessions (user_id, kind);

-- +goose Down

DROP TABLE IF EXISTS webauthn_sessions;
DROP TABLE IF EXISTS webauthn_credentials;
