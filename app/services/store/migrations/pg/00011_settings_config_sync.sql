-- +goose Up
-- Portable: boolean→INTEGER 0/1.

ALTER TABLE settings_config
    ADD COLUMN IF NOT EXISTS path           TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS pending_reload INTEGER NOT NULL DEFAULT 0;

-- +goose Down

ALTER TABLE settings_config
    DROP COLUMN IF EXISTS pending_reload,
    DROP COLUMN IF EXISTS path;
