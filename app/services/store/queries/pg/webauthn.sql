-- name: UpsertWebAuthnSession :exec
INSERT INTO webauthn_sessions (id, user_id, kind, session_data, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (id) DO UPDATE SET
    session_data = EXCLUDED.session_data,
    expires_at = EXCLUDED.expires_at;

-- name: GetWebAuthnSession :one
SELECT id, user_id, kind, session_data, expires_at, created_at
FROM webauthn_sessions
WHERE id = $1 AND user_id = $2 AND expires_at > sqlc.arg(now);

-- name: DeleteWebAuthnSession :exec
DELETE FROM webauthn_sessions WHERE id = $1;

-- name: InsertWebAuthnCredential :one
INSERT INTO webauthn_credentials (id, user_id, credential_id, public_key, sign_count, aaguid,
    created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, user_id, credential_id, public_key, sign_count, aaguid, created_at, deleted_at;

-- name: ListWebAuthnCredentialsByUserID :many
SELECT id, user_id, credential_id, public_key, sign_count, aaguid, created_at, deleted_at
FROM webauthn_credentials
WHERE user_id = $1 AND deleted_at IS NULL;

-- name: UpdateWebAuthnCredentialSignCount :exec
UPDATE webauthn_credentials
SET sign_count = $3, updated_at = sqlc.arg(updated_at)
WHERE user_id = $1 AND credential_id = $2 AND deleted_at IS NULL;
