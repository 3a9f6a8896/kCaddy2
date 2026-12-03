-- +goose Up
-- Signatures catalog (kcaddy-mgt Postgres only). UUIDv7 and timestamps are
-- assigned in Go — no DB-side UUID function, no NOW() defaults.

CREATE TABLE IF NOT EXISTS signatures (
    id                      UUID PRIMARY KEY,
    kind                    TEXT NOT NULL,
    value                   TEXT NOT NULL,
    client_value            TEXT,
    verdict                 TEXT NOT NULL,
    mode                    TEXT NOT NULL,
    origin                  TEXT NOT NULL,
    first_seen_at           TIMESTAMPTZ NOT NULL,
    last_seen_at            TIMESTAMPTZ NOT NULL,
    last_seen_site          TEXT,
    seen_count              BIGINT NOT NULL DEFAULT 1,
    ja4_a                   TEXT,
    ja4_b                   TEXT,
    ja4_c                   TEXT,
    ja4_overridden          BOOLEAN NOT NULL DEFAULT false,
    ja4_override_header     TEXT,
    ja4_known_application   TEXT,
    ja4_known_library       TEXT,
    geo_country             TEXT,
    geo_subdivision         TEXT,
    geo_city                TEXT,
    geo_lat                 DOUBLE PRECISION,
    geo_lon                 DOUBLE PRECISION,
    geo_accuracy_km         DOUBLE PRECISION,
    asn                     INTEGER,
    as_org                  TEXT,
    ua_family               TEXT,
    ua_major                TEXT,
    ua_os_family            TEXT,
    ua_device_family        TEXT,
    ua_is_bot_token         BOOLEAN NOT NULL DEFAULT false,
    created_at              TIMESTAMPTZ NOT NULL,
    updated_at              TIMESTAMPTZ NOT NULL,
    deleted_at              TIMESTAMPTZ,
    CONSTRAINT signatures_kind_check CHECK (kind IN ('ip', 'ua', 'ja4')),
    CONSTRAINT signatures_verdict_check CHECK (verdict IN ('good', 'bad')),
    CONSTRAINT signatures_mode_check CHECK (mode IN ('not_detect', 'detect_only')),
    CONSTRAINT signatures_origin_check CHECK (origin IN ('ingest', 'manual', 'import'))
);

CREATE UNIQUE INDEX IF NOT EXISTS signatures_kind_value_live
    ON signatures (kind, value)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS signatures_live_last_seen
    ON signatures (last_seen_at DESC, id DESC)
    WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS signature_list_sources (
    id                  UUID PRIMARY KEY,
    module_id           TEXT UNIQUE NOT NULL,
    kind                TEXT NOT NULL,
    target              TEXT NOT NULL,
    role                TEXT NOT NULL,
    source_type         TEXT NOT NULL,
    url                 TEXT,
    path                TEXT,
    format              TEXT,
    comment_prefix      TEXT,
    separator           TEXT,
    refresh_interval    TEXT,
    if_modified_since   BOOLEAN NOT NULL DEFAULT false,
    license             TEXT,
    last_refresh_at     TIMESTAMPTZ,
    last_error          TEXT,
    created_at          TIMESTAMPTZ NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL,
    deleted_at          TIMESTAMPTZ,
    CONSTRAINT signature_list_sources_kind_check
        CHECK (kind IN ('list', 'enrichment', 'local_catalog')),
    CONSTRAINT signature_list_sources_target_check
        CHECK (target IN ('ip', 'ua', 'ja4')),
    CONSTRAINT signature_list_sources_role_check
        CHECK (role IN ('blacklist', 'whitelist', 'enrich')),
    CONSTRAINT signature_list_sources_type_check
        CHECK (source_type IN ('http', 'file'))
);

CREATE TABLE IF NOT EXISTS signature_list_memberships (
    signature_id    UUID NOT NULL REFERENCES signatures (id),
    source_id       UUID NOT NULL REFERENCES signature_list_sources (id),
    role            TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (signature_id, source_id),
    CONSTRAINT signature_list_memberships_role_check
        CHECK (role IN ('blacklist', 'whitelist', 'enrich'))
);

CREATE INDEX IF NOT EXISTS signature_list_memberships_source
    ON signature_list_memberships (source_id);

-- +goose Down
DROP TABLE IF EXISTS signature_list_memberships;
DROP TABLE IF EXISTS signature_list_sources;
DROP TABLE IF EXISTS signatures;
