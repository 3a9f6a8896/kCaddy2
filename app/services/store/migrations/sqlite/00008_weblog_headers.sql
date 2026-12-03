-- +goose Up
ALTER TABLE weblogs ADD COLUMN request_headers TEXT;

-- +goose Down
ALTER TABLE weblogs DROP COLUMN request_headers;
