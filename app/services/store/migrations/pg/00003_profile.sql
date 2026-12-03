-- +goose Up
-- Portable: uuid→TEXT, jsonb→TEXT, timestamptz→TEXT.

CREATE TABLE IF NOT EXISTS two_factor_devices (
    id         TEXT NOT NULL PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    label      TEXT,
    blob       TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    deleted_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS totp_enrollments (
    id         TEXT NOT NULL PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    secret     TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS profile_engagement_links (
    user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    engagement_id  TEXT NOT NULL,
    role           TEXT NOT NULL DEFAULT 'user',
    PRIMARY KEY (user_id, engagement_id)
);

-- +goose Down

DROP TABLE IF EXISTS profile_engagement_links;
DROP TABLE IF EXISTS totp_enrollments;
DROP TABLE IF EXISTS two_factor_devices;
