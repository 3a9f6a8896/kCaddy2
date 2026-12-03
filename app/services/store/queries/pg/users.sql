-- name: ListUsers :many
SELECT id, alias, first_name, last_name, email, photo_url,
       require_password_change, is_admin, created_at, updated_at, deleted_at
FROM users
WHERE deleted_at IS NULL
ORDER BY created_at, id;

-- name: ListUsersForBackup :many
SELECT id, alias, password_hash, first_name, last_name, email
FROM users
WHERE deleted_at IS NULL
ORDER BY created_at, id;

-- name: UpsertBackupUser :exec
INSERT INTO users (id, alias, password_hash, first_name, last_name, email,
    created_at, updated_at, deleted_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULL)
ON CONFLICT (id) DO UPDATE SET
    alias = EXCLUDED.alias,
    password_hash = EXCLUDED.password_hash,
    first_name = COALESCE(EXCLUDED.first_name, users.first_name),
    last_name = COALESCE(EXCLUDED.last_name, users.last_name),
    email = COALESCE(EXCLUDED.email, users.email),
    updated_at = EXCLUDED.updated_at,
    deleted_at = NULL;

-- name: AdminCreateUser :one
INSERT INTO users (id, alias, password_hash, first_name, last_name, email,
    require_password_change, account_kind, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, alias, first_name, last_name, email, photo_url,
          require_password_change, is_admin, created_at, updated_at, deleted_at;

-- name: AdminGetUser :one
SELECT id, alias, first_name, last_name, email, photo_url,
       require_password_change, is_admin, created_at, updated_at, deleted_at
FROM users
WHERE id = $1 AND deleted_at IS NULL;

-- name: AdminUpdateUser :one
UPDATE users
SET alias      = COALESCE($2, alias),
    first_name = COALESCE($3, first_name),
    last_name  = COALESCE($4, last_name),
    email      = COALESCE($5, email),
    photo_url  = COALESCE($6, photo_url),
    updated_at = sqlc.arg(updated_at)
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, alias, first_name, last_name, email, photo_url,
          require_password_change, is_admin, created_at, updated_at, deleted_at;

-- name: AdminSoftDeleteUser :exec
UPDATE users SET deleted_at = sqlc.arg(deleted_at), updated_at = sqlc.arg(updated_at)
WHERE id = $1 AND deleted_at IS NULL;

-- name: AdminSetUserPasswordHash :exec
UPDATE users
SET password_hash = $2, require_password_change = $3, updated_at = sqlc.arg(updated_at)
WHERE id = $1 AND deleted_at IS NULL;

-- name: ListRoles :many
SELECT id, name, description FROM roles ORDER BY id;

-- name: ListUsersByRole :many
SELECT u.id, u.alias, u.first_name, u.last_name, u.email, u.photo_url,
       u.require_password_change, u.is_admin, u.created_at, u.updated_at, u.deleted_at
FROM users u
JOIN user_roles ur ON ur.user_id = u.id
WHERE ur.role_id = $1 AND u.deleted_at IS NULL;

-- name: DeleteUserRole :exec
DELETE FROM user_roles WHERE user_id = $1;

-- name: ListUserSessions :many
SELECT id, user_id, access_token, expires_at, created_at, last_active
FROM sessions
WHERE user_id = $1
ORDER BY created_at DESC, id DESC;

-- name: DeleteUserSession :exec
DELETE FROM sessions WHERE id = $1 AND user_id = $2;

-- name: RevokeAllUserSessions :exec
DELETE FROM sessions WHERE user_id = $1;

-- name: ListUserSessionAccessTokens :many
SELECT access_token FROM sessions WHERE user_id = $1;

-- name: GetUserSessionAccessTokenByID :one
SELECT access_token FROM sessions WHERE id = $1 AND user_id = $2;

-- name: ListUserTwoFactorDevices :many
SELECT id, user_id, kind, label, created_at
FROM two_factor_devices
WHERE user_id = $1 AND deleted_at IS NULL
ORDER BY created_at, id;

-- name: SoftDeleteUserDevice :exec
UPDATE two_factor_devices SET deleted_at = sqlc.arg(deleted_at)
WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL;

-- name: CountUserDevices :one
SELECT COUNT(*) FROM two_factor_devices WHERE user_id = $1 AND deleted_at IS NULL;

-- name: SoftDeleteAllUserDevices :exec
UPDATE two_factor_devices SET deleted_at = sqlc.arg(deleted_at)
WHERE user_id = $1 AND deleted_at IS NULL;
