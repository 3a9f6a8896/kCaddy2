-- +goose Up
-- Portable: bigint→INTEGER, jsonb→TEXT, timestamptz→TEXT, boolean→INTEGER 0/1.
-- updated_at set by application, not by DEFAULT NOW().

CREATE TABLE IF NOT EXISTS settings_config (
    id         INTEGER NOT NULL PRIMARY KEY DEFAULT 1,
    content    TEXT NOT NULL DEFAULT '# config\n',
    version    TEXT NOT NULL DEFAULT 'cfg-v1',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT '1970-01-01T00:00:00Z',
    CONSTRAINT single_row CHECK (id = 1)
);
INSERT INTO settings_config (id, content, version, updated_at)
VALUES (1, '# mock config\napp:\n  name: kcaddy\n', 'cfg-v1', '1970-01-01T00:00:00Z')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS settings_secrets (
    key         TEXT NOT NULL PRIMARY KEY,
    is_set      INTEGER NOT NULL DEFAULT 0,
    last_set_at TIMESTAMPTZ
);
INSERT INTO settings_secrets (key, is_set, last_set_at) VALUES
    ('SMTP_PASSWORD', 0, NULL),
    ('JWT_SECRET',    1, NULL),
    ('DB_PASSWORD',   0, NULL)
ON CONFLICT (key) DO NOTHING;

CREATE TABLE IF NOT EXISTS settings_server (
    id           INTEGER NOT NULL PRIMARY KEY DEFAULT 1,
    http_port    INTEGER NOT NULL DEFAULT 8080,
    transport    TEXT NOT NULL DEFAULT 'http',
    ssl_mode     TEXT,
    rate_limit   TEXT,
    certificate  TEXT,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT '1970-01-01T00:00:00Z',
    CONSTRAINT single_row CHECK (id = 1)
);
INSERT INTO settings_server (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS settings_security (
    id                  INTEGER NOT NULL PRIMARY KEY DEFAULT 1,
    lockout_threshold   INTEGER NOT NULL DEFAULT 5,
    rate_limit_rps      INTEGER NOT NULL DEFAULT 100,
    password_policy     TEXT NOT NULL DEFAULT '{"min_length":12,"min_character_classes":3,"min_strength_score":3}',
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT '1970-01-01T00:00:00Z',
    CONSTRAINT single_row CHECK (id = 1)
);
INSERT INTO settings_security (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS sending_profiles (
    id                    TEXT NOT NULL PRIMARY KEY,
    name                  TEXT NOT NULL,
    from_address          TEXT NOT NULL,
    auth_enabled          INTEGER,
    credential_secret_key TEXT,
    dkim_selector         TEXT,
    dkim_signing          INTEGER,
    domain                TEXT,
    ehlo_hostname         TEXT,
    envelope_from         TEXT,
    transport_security    TEXT,
    created_at            TIMESTAMPTZ NOT NULL,
    updated_at            TIMESTAMPTZ NOT NULL,
    deleted_at            TIMESTAMPTZ
);

-- +goose Down

DROP TABLE IF EXISTS sending_profiles;
DROP TABLE IF EXISTS settings_security;
DROP TABLE IF EXISTS settings_server;
DROP TABLE IF EXISTS settings_secrets;
DROP TABLE IF EXISTS settings_config;
