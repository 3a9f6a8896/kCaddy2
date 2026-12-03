-- +goose Up
-- Portable: uuid→TEXT, timestamptz→TEXT, boolean→INTEGER 0/1.

CREATE TABLE IF NOT EXISTS engagements (
    id               TEXT NOT NULL PRIMARY KEY,
    name             TEXT NOT NULL,
    alias            TEXT UNIQUE NOT NULL,
    active           INTEGER NOT NULL DEFAULT 1,
    customer_name    TEXT,
    physical_address TEXT,
    contact_name     TEXT,
    contact_email    TEXT,
    contact_phone    TEXT,
    description      TEXT,
    created_by       TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL,
    deleted_at       TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS engagement_members (
    engagement_id    TEXT NOT NULL REFERENCES engagements(id) ON DELETE CASCADE,
    user_id          TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    engagement_role  TEXT NOT NULL DEFAULT 'user',
    PRIMARY KEY (engagement_id, user_id)
);

-- +goose Down

DROP TABLE IF EXISTS engagement_members;
DROP TABLE IF EXISTS engagements;
