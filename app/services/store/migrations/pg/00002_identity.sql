-- +goose Up
-- Portable type-map: uuid→TEXT, timestamptz→TEXT, TEXT[]→TEXT(json), boolean→INTEGER 0/1.
-- No gen_random_uuid(), no NOW() DB defaults — all generated in Go (UUIDv7 canonical lowercase).

CREATE TABLE IF NOT EXISTS roles (
    id   TEXT NOT NULL PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT
);

INSERT INTO roles (id, name, description) VALUES
    ('admin',  'Administrator', 'Full system access'),
    ('user',   'User',          'Standard user'),
    ('reader', 'Reader',        'Read only')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS users (
    id                      TEXT NOT NULL PRIMARY KEY,
    alias                   TEXT UNIQUE NOT NULL,
    password_hash           TEXT NOT NULL,
    first_name              TEXT,
    last_name               TEXT,
    email                   TEXT,
    photo_url               TEXT,
    failed_attempts         INTEGER NOT NULL DEFAULT 0,
    locked_until            TEXT,
    require_password_change INTEGER NOT NULL DEFAULT 0,
    account_kind            TEXT NOT NULL DEFAULT 'normal',
    is_admin                INTEGER NOT NULL DEFAULT 0,
    created_at              TIMESTAMPTZ NOT NULL,
    updated_at              TIMESTAMPTZ NOT NULL,
    deleted_at              TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS user_roles (
    user_id  TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id  TEXT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);

CREATE TABLE IF NOT EXISTS sessions (
    id           TEXT NOT NULL PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    access_token TEXT UNIQUE NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    last_active  TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS refresh_tokens (
    token_hash   TEXT NOT NULL PRIMARY KEY,
    session_id   TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL
);

-- methods stored as JSON array text e.g. '["totp","passkey"]'.
CREATE TABLE IF NOT EXISTS auth_challenges (
    id         TEXT NOT NULL PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    methods    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS password_reset_tokens (
    token_hash  TEXT NOT NULL PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL
);

-- +goose Down

DROP TABLE IF EXISTS password_reset_tokens;
DROP TABLE IF EXISTS auth_challenges;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS roles;
