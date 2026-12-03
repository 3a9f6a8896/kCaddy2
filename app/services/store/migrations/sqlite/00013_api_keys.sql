-- +goose Up
CREATE TABLE IF NOT EXISTS api_keys (
    id           TEXT NOT NULL PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    secret_hash  TEXT NOT NULL,
    prefix       TEXT NOT NULL,
    label        TEXT NOT NULL,
    last_used_at TIMESTAMP,
    expires_at   TIMESTAMP,
    revoked_at   TIMESTAMP,
    created_at   TIMESTAMP NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_api_keys_prefix   ON api_keys(prefix);
CREATE INDEX IF NOT EXISTS idx_api_keys_user_id  ON api_keys(user_id);

ALTER TABLE refresh_tokens ADD COLUMN family     TEXT;
ALTER TABLE refresh_tokens ADD COLUMN generation INTEGER NOT NULL DEFAULT 0;
ALTER TABLE refresh_tokens ADD COLUMN is_revoked INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE refresh_tokens DROP COLUMN is_revoked;
ALTER TABLE refresh_tokens DROP COLUMN generation;
ALTER TABLE refresh_tokens DROP COLUMN family;
DROP INDEX IF EXISTS idx_api_keys_user_id;
DROP INDEX IF EXISTS idx_api_keys_prefix;
DROP TABLE IF EXISTS api_keys;
