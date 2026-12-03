-- +goose Up
-- SQLite: multi-column ADD not supported; split into separate statements.
ALTER TABLE settings_config ADD COLUMN path           TEXT NOT NULL DEFAULT '';
ALTER TABLE settings_config ADD COLUMN pending_reload INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE settings_config DROP COLUMN pending_reload;
ALTER TABLE settings_config DROP COLUMN path;
