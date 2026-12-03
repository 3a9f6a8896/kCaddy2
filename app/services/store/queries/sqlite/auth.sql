-- name: GetUserByAlias :one
SELECT u.id, u.alias, u.password_hash, u.first_name, u.last_name, u.email, u.photo_url,
       u.failed_attempts, u.locked_until, u.require_password_change,
       u.account_kind, u.is_admin, u.created_at, u.updated_at, u.deleted_at
FROM users u
WHERE u.alias = ? AND u.deleted_at IS NULL;

-- name: GetUserByID :one
SELECT u.id, u.alias, u.password_hash, u.first_name, u.last_name, u.email, u.photo_url,
       u.failed_attempts, u.locked_until, u.require_password_change,
       u.account_kind, u.is_admin, u.created_at, u.updated_at, u.deleted_at
FROM users u
WHERE u.id = ? AND u.deleted_at IS NULL;

-- name: CreateUser :one
INSERT INTO users (id, alias, password_hash, first_name, last_name, email,
    account_kind, is_admin, require_password_change, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id, alias, password_hash, first_name, last_name, email, photo_url,
          failed_attempts, locked_until, require_password_change,
          account_kind, is_admin, created_at, updated_at, deleted_at;

-- name: UpdateUserPasswordHash :exec
UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?;

-- name: UpdateUserAccountKind :exec
UPDATE users SET account_kind = ?, updated_at = ? WHERE id = ?;

-- name: UpsertUserRole :exec
INSERT INTO user_roles (user_id, role_id) VALUES (?, ?) ON CONFLICT DO NOTHING;

-- name: GetUserRoles :many
SELECT r.id, r.name, r.description
FROM roles r
JOIN user_roles ur ON ur.role_id = r.id
WHERE ur.user_id = ?;

-- name: CreateSession :one
INSERT INTO sessions (id, user_id, access_token, expires_at, created_at, last_active)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING id, user_id, access_token, expires_at, created_at, last_active;

-- name: GetSessionByToken :one
SELECT id, user_id, access_token, expires_at, created_at, last_active
FROM sessions
WHERE access_token = ? AND expires_at > ?;

-- name: GetSessionByID :one
SELECT id, user_id, access_token, expires_at, created_at, last_active
FROM sessions
WHERE id = ? AND expires_at > ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE access_token = ?;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (token_hash, session_id, created_at) VALUES (?, ?, ?);

-- name: GetRefreshToken :one
SELECT token_hash, session_id, created_at, family, generation, is_revoked
FROM refresh_tokens
WHERE token_hash = ?;

-- name: DeleteRefreshToken :exec
DELETE FROM refresh_tokens WHERE token_hash = ?;

-- name: CreateChallenge :one
INSERT INTO auth_challenges (id, user_id, methods, created_at, expires_at)
VALUES (?, ?, ?, ?, ?)
RETURNING id, user_id, methods, created_at, expires_at;

-- name: GetChallenge :one
SELECT id, user_id, methods, created_at, expires_at
FROM auth_challenges
WHERE id = ? AND expires_at > ?;

-- name: DeleteChallenge :exec
DELETE FROM auth_challenges WHERE id = ?;

-- name: CreateResetToken :exec
INSERT INTO password_reset_tokens (token_hash, user_id, created_at, expires_at)
VALUES (?, ?, ?, ?);

-- name: GetResetToken :one
SELECT token_hash, user_id, created_at, expires_at
FROM password_reset_tokens
WHERE token_hash = ? AND expires_at > ?;

-- name: DeleteResetToken :exec
DELETE FROM password_reset_tokens WHERE token_hash = ?;

-- name: IncrementUserFailedAttempts :one
UPDATE users
SET failed_attempts = failed_attempts + 1,
    locked_until = CASE
        WHEN failed_attempts + 1 >= ? THEN ?
        ELSE locked_until
    END,
    updated_at = ?
WHERE id = ? AND deleted_at IS NULL
RETURNING failed_attempts, locked_until;

-- name: ResetUserFailedAttempts :exec
UPDATE users SET failed_attempts = 0, locked_until = NULL, updated_at = ?
WHERE id = ? AND deleted_at IS NULL;

-- name: ListPasskeyDevicesByUserID :many
SELECT id, kind, blob
FROM two_factor_devices
WHERE user_id = ? AND kind = 'passkey' AND deleted_at IS NULL;

-- name: ListTwoFactorKindsByUserID :many
SELECT DISTINCT kind
FROM two_factor_devices
WHERE user_id = ? AND deleted_at IS NULL;

-- API Keys

-- name: CreateApiKey :exec
INSERT INTO api_keys (id, user_id, secret_hash, prefix, label, created_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: GetApiKeysByUserID :many
SELECT id, user_id, secret_hash, prefix, label, last_used_at, expires_at, revoked_at, created_at
FROM api_keys
WHERE user_id = ?
ORDER BY created_at DESC;

-- name: GetApiKeysByPrefix :many
SELECT id, user_id, secret_hash, prefix, label, last_used_at, expires_at, revoked_at, created_at
FROM api_keys
WHERE prefix = ?
  AND revoked_at IS NULL
  AND (expires_at IS NULL OR expires_at > ?);

-- name: GetApiKeyByID :one
SELECT id, user_id, secret_hash, prefix, label, last_used_at, expires_at, revoked_at, created_at
FROM api_keys
WHERE id = ? AND user_id = ?;

-- name: RevokeApiKey :exec
UPDATE api_keys SET revoked_at = ?
WHERE id = ? AND user_id = ? AND revoked_at IS NULL;

-- name: TouchApiKeyLastUsed :exec
UPDATE api_keys SET last_used_at = ? WHERE id = ?;

-- Client credential refresh tokens

-- name: CreateClientRefreshToken :exec
INSERT INTO refresh_tokens (token_hash, session_id, family, generation, created_at)
VALUES (?, ?, ?, ?, ?);

-- name: MarkRefreshTokenRevoked :exec
UPDATE refresh_tokens SET is_revoked = 1 WHERE token_hash = ?;

-- name: RevokeTokenFamily :exec
UPDATE refresh_tokens SET is_revoked = 1 WHERE family = ?;
