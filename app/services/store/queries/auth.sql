-- name: GetUserByAlias :one
SELECT u.id, u.alias, u.password_hash, u.first_name, u.last_name, u.email, u.photo_url,
       u.failed_attempts, u.locked_until, u.require_password_change,
       u.account_kind, u.is_admin, u.created_at, u.updated_at, u.deleted_at
FROM users u
WHERE u.alias = $1 AND u.deleted_at IS NULL;

-- name: GetUserByID :one
SELECT u.id, u.alias, u.password_hash, u.first_name, u.last_name, u.email, u.photo_url,
       u.failed_attempts, u.locked_until, u.require_password_change,
       u.account_kind, u.is_admin, u.created_at, u.updated_at, u.deleted_at
FROM users u
WHERE u.id = $1 AND u.deleted_at IS NULL;

-- name: CreateUser :one
INSERT INTO users (id, alias, password_hash, first_name, last_name, email,
    account_kind, is_admin, require_password_change, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, alias, password_hash, first_name, last_name, email, photo_url,
          failed_attempts, locked_until, require_password_change,
          account_kind, is_admin, created_at, updated_at, deleted_at;

-- name: UpdateUserPasswordHash :exec
UPDATE users SET password_hash = $2, updated_at = $3 WHERE id = $1;

-- name: UpdateUserAccountKind :exec
UPDATE users SET account_kind = $2, updated_at = $3 WHERE id = $1;

-- name: UpsertUserRole :exec
INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: GetUserRoles :many
SELECT r.id, r.name, r.description
FROM roles r
JOIN user_roles ur ON ur.role_id = r.id
WHERE ur.user_id = $1;

-- name: CreateSession :one
INSERT INTO sessions (id, user_id, access_token, expires_at, created_at, last_active)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, user_id, access_token, expires_at, created_at, last_active;

-- name: GetSessionByToken :one
SELECT id, user_id, access_token, expires_at, created_at, last_active
FROM sessions
WHERE access_token = $1 AND expires_at > sqlc.arg(now);

-- name: GetSessionByID :one
SELECT id, user_id, access_token, expires_at, created_at, last_active
FROM sessions
WHERE id = $1 AND expires_at > sqlc.arg(now);

-- name: DeleteSession :exec
DELETE FROM sessions WHERE access_token = $1;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = $1;

-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (token_hash, session_id, created_at) VALUES ($1, $2, $3);

-- name: GetRefreshToken :one
SELECT token_hash, session_id, created_at
FROM refresh_tokens
WHERE token_hash = $1;

-- name: DeleteRefreshToken :exec
DELETE FROM refresh_tokens WHERE token_hash = $1;

-- name: CreateChallenge :one
INSERT INTO auth_challenges (id, user_id, methods, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, user_id, methods, created_at, expires_at;

-- name: GetChallenge :one
SELECT id, user_id, methods, created_at, expires_at
FROM auth_challenges
WHERE id = $1 AND expires_at > sqlc.arg(now);

-- name: DeleteChallenge :exec
DELETE FROM auth_challenges WHERE id = $1;

-- name: CreateResetToken :exec
INSERT INTO password_reset_tokens (token_hash, user_id, created_at, expires_at)
VALUES ($1, $2, $3, $4);

-- name: GetResetToken :one
SELECT token_hash, user_id, created_at, expires_at
FROM password_reset_tokens
WHERE token_hash = $1 AND expires_at > sqlc.arg(now);

-- name: DeleteResetToken :exec
DELETE FROM password_reset_tokens WHERE token_hash = $1;

-- name: IncrementUserFailedAttempts :one
UPDATE users
SET failed_attempts = failed_attempts + 1,
    locked_until = CASE
        WHEN failed_attempts + 1 >= $2 THEN sqlc.arg(locked_until_value)
        ELSE locked_until
    END,
    updated_at = sqlc.arg(updated_at)
WHERE id = $1 AND deleted_at IS NULL
RETURNING failed_attempts, locked_until;

-- name: ResetUserFailedAttempts :exec
UPDATE users SET failed_attempts = 0, locked_until = NULL, updated_at = $2
WHERE id = $1 AND deleted_at IS NULL;

-- name: ListPasskeyDevicesByUserID :many
SELECT id, kind, blob
FROM two_factor_devices
WHERE user_id = $1 AND kind = 'passkey' AND deleted_at IS NULL;

-- name: ListTwoFactorKindsByUserID :many
SELECT DISTINCT kind
FROM two_factor_devices
WHERE user_id = $1 AND deleted_at IS NULL;
