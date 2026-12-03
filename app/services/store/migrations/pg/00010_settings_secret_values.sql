-- +goose Up
-- Portable: timestamptz→TEXT.

CREATE TABLE IF NOT EXISTS settings_secret_values (
    key              TEXT NOT NULL PRIMARY KEY REFERENCES settings_secrets(key) ON DELETE CASCADE,
    value_encrypted  TEXT NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL
);

-- +goose Down

DROP TABLE IF EXISTS settings_secret_values;
