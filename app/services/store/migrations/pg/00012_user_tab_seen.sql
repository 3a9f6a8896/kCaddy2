-- +goose Up
-- Portable: uuid→TEXT, timestamptz→TEXT.
CREATE TABLE IF NOT EXISTS user_tab_seen (
    user_id  TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic    TEXT NOT NULL,
    seen_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, topic)
);

-- +goose Down
DROP TABLE IF EXISTS user_tab_seen;
