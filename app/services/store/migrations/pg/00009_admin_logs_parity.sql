-- +goose Up
-- Portable: uuid→TEXT, boolean→INTEGER.
ALTER TABLE weblogs ADD COLUMN IF NOT EXISTS user_id      TEXT REFERENCES users(id);
ALTER TABLE weblogs ADD COLUMN IF NOT EXISTS user_alias   TEXT;
ALTER TABLE weblogs ADD COLUMN IF NOT EXISTS session_id   TEXT;
ALTER TABLE weblogs ADD COLUMN IF NOT EXISTS session_label TEXT;
ALTER TABLE weblogs ADD COLUMN IF NOT EXISTS authenticated INTEGER NOT NULL DEFAULT 0;

ALTER TABLE events ADD COLUMN IF NOT EXISTS actor_user_id    TEXT REFERENCES users(id);
ALTER TABLE events ADD COLUMN IF NOT EXISTS actor_alias      TEXT;
ALTER TABLE events ADD COLUMN IF NOT EXISTS actor_session_id TEXT;
ALTER TABLE events ADD COLUMN IF NOT EXISTS session_label    TEXT;

CREATE TABLE IF NOT EXISTS event_suppressions (
    event_id   TEXT NOT NULL PRIMARY KEY REFERENCES events(id),
    deleted_at TIMESTAMPTZ NOT NULL,
    deleted_by TEXT REFERENCES users(id)
);

-- +goose Down
DROP TABLE IF EXISTS event_suppressions;
ALTER TABLE events DROP COLUMN IF EXISTS session_label;
ALTER TABLE events DROP COLUMN IF EXISTS actor_session_id;
ALTER TABLE events DROP COLUMN IF EXISTS actor_alias;
ALTER TABLE events DROP COLUMN IF EXISTS actor_user_id;
ALTER TABLE weblogs DROP COLUMN IF EXISTS authenticated;
ALTER TABLE weblogs DROP COLUMN IF EXISTS session_label;
ALTER TABLE weblogs DROP COLUMN IF EXISTS session_id;
ALTER TABLE weblogs DROP COLUMN IF EXISTS user_alias;
ALTER TABLE weblogs DROP COLUMN IF EXISTS user_id;
