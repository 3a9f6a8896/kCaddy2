-- +goose Up
-- Portable type-map: uuid→TEXT, timestamptz→TIMESTAMPTZ (pg native), boolean→INTEGER 0/1 in SQLite.
-- No gen_random_uuid(), no NOW() DB defaults — all generated in Go.

CREATE TABLE IF NOT EXISTS api_keys (
    id           TEXT NOT NULL PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    secret_hash  TEXT NOT NULL,
    prefix       TEXT NOT NULL,
    label        TEXT NOT NULL,
    last_used_at TIMESTAMPTZ,
    expires_at   TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_api_keys_prefix   ON api_keys(prefix);
CREATE INDEX IF NOT EXISTS idx_api_keys_user_id  ON api_keys(user_id);

-- Extend refresh_tokens for client-credential token families.
-- family: NULL for browser session tokens; UUID for client credential chains.
-- generation: monotonically increases on each client-token rotation.
-- is_revoked: 1 when a replay was detected and the whole family was revoked.
ALTER TABLE refresh_tokens ADD COLUMN family     TEXT;
ALTER TABLE refresh_tokens ADD COLUMN generation INTEGER NOT NULL DEFAULT 0;
ALTER TABLE refresh_tokens ADD COLUMN is_revoked INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS is_revoked;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS generation;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS family;
DROP INDEX IF EXISTS idx_api_keys_user_id;
DROP INDEX IF EXISTS idx_api_keys_prefix;
DROP TABLE IF EXISTS api_keys;
