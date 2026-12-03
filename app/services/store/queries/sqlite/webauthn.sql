-- name: UpsertWebAuthnSession :exec
INSERT INTO webauthn_sessions (id, user_id, kind, session_data, expires_at, created_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    session_data = EXCLUDED.session_data,
    expires_at = EXCLUDED.expires_at;

-- name: GetWebAuthnSession :one
SELECT id, user_id, kind, session_data, expires_at, created_at
FROM webauthn_sessions
WHERE id = ? AND user_id = ? AND expires_at > ?;

-- name: DeleteWebAuthnSession :exec
DELETE FROM webauthn_sessions WHERE id = ?;

-- name: InsertWebAuthnCredential :one
INSERT INTO webauthn_credentials (id, user_id, credential_id, public_key, sign_count, aaguid,
    created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id, user_id, credential_id, public_key, sign_count, aaguid, created_at, deleted_at;

-- name: ListWebAuthnCredentialsByUserID :many
SELECT id, user_id, credential_id, public_key, sign_count, aaguid, created_at, deleted_at
FROM webauthn_credentials
WHERE user_id = ? AND deleted_at IS NULL;

-- name: UpdateWebAuthnCredentialSignCount :exec
UPDATE webauthn_credentials
SET sign_count = ?, updated_at = ?
WHERE user_id = ? AND credential_id = ? AND deleted_at IS NULL;
