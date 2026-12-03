-- +goose Up
-- SQLite: IF NOT EXISTS removed (goose tracks versions, no need for idempotent DDL).
ALTER TABLE weblogs ADD COLUMN user_id       TEXT REFERENCES users(id);
ALTER TABLE weblogs ADD COLUMN user_alias    TEXT;
ALTER TABLE weblogs ADD COLUMN session_id    TEXT;
ALTER TABLE weblogs ADD COLUMN session_label TEXT;
ALTER TABLE weblogs ADD COLUMN authenticated INTEGER NOT NULL DEFAULT 0;

ALTER TABLE events ADD COLUMN actor_user_id    TEXT REFERENCES users(id);
ALTER TABLE events ADD COLUMN actor_alias      TEXT;
ALTER TABLE events ADD COLUMN actor_session_id TEXT;
ALTER TABLE events ADD COLUMN session_label    TEXT;

CREATE TABLE IF NOT EXISTS event_suppressions (
    event_id   TEXT NOT NULL PRIMARY KEY REFERENCES events(id),
    deleted_at TIMESTAMP NOT NULL,
    deleted_by TEXT REFERENCES users(id)
);

-- +goose Down
DROP TABLE IF EXISTS event_suppressions;
ALTER TABLE events DROP COLUMN session_label;
ALTER TABLE events DROP COLUMN actor_session_id;
ALTER TABLE events DROP COLUMN actor_alias;
ALTER TABLE events DROP COLUMN actor_user_id;
ALTER TABLE weblogs DROP COLUMN authenticated;
ALTER TABLE weblogs DROP COLUMN session_label;
ALTER TABLE weblogs DROP COLUMN session_id;
ALTER TABLE weblogs DROP COLUMN user_alias;
ALTER TABLE weblogs DROP COLUMN user_id;
