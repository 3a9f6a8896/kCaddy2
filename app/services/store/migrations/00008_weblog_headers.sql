-- +goose Up
ALTER TABLE weblogs ADD COLUMN IF NOT EXISTS request_headers TEXT;

-- +goose Down
ALTER TABLE weblogs DROP COLUMN IF EXISTS request_headers;
