-- +goose Up
-- Signature events (INSERT-only payload) and origin=honeypot on signatures.
-- UUIDv7 and timestamps are assigned in Go — no DB-side UUID function, no NOW() defaults.

ALTER TABLE signatures DROP CONSTRAINT signatures_origin_check;
ALTER TABLE signatures ADD CONSTRAINT signatures_origin_check CHECK (origin IN ('ingest','manual','import','honeypot'));

CREATE TABLE IF NOT EXISTS signature_events (
    id               UUID PRIMARY KEY,
    signature_id     UUID NOT NULL REFERENCES signatures (id),
    kind             TEXT NOT NULL,
    value            TEXT NOT NULL,
    verdict          TEXT NOT NULL,
    previous_verdict TEXT,
    origin           TEXT NOT NULL,
    site             TEXT,
    path             TEXT,
    occurred_at      TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    deleted_at       TIMESTAMPTZ,
    CONSTRAINT signature_events_kind_check CHECK (kind IN ('ip','ua','ja4')),
    CONSTRAINT signature_events_verdict_check CHECK (verdict IN ('good','bad')),
    CONSTRAINT signature_events_previous_verdict_check CHECK (previous_verdict IN ('good','bad')),
    CONSTRAINT signature_events_origin_check CHECK (origin IN ('ingest','manual','import','honeypot'))
);

CREATE INDEX IF NOT EXISTS signature_events_sig_occurred
    ON signature_events (signature_id, occurred_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS signature_events;

-- Restore the 3-value origin CHECK only when no honeypot rows remain.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM signatures WHERE origin = 'honeypot') THEN
        RAISE EXCEPTION 'cannot restore signatures_origin_check: honeypot rows exist';
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE signatures DROP CONSTRAINT signatures_origin_check;
ALTER TABLE signatures ADD CONSTRAINT signatures_origin_check CHECK (origin IN ('ingest','manual','import'));
