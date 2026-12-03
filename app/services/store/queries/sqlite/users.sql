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
VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL)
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
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id, alias, first_name, last_name, email, photo_url,
          require_password_change, is_admin, created_at, updated_at, deleted_at;

-- name: AdminGetUser :one
SELECT id, alias, first_name, last_name, email, photo_url,
       require_password_change, is_admin, created_at, updated_at, deleted_at
FROM users
WHERE id = ? AND deleted_at IS NULL;

-- name: AdminUpdateUser :one
UPDATE users
SET alias      = COALESCE(?, alias),
    first_name = COALESCE(?, first_name),
    last_name  = COALESCE(?, last_name),
    email      = COALESCE(?, email),
    photo_url  = COALESCE(?, photo_url),
    updated_at = ?
WHERE id = ? AND deleted_at IS NULL
RETURNING id, alias, first_name, last_name, email, photo_url,
          require_password_change, is_admin, created_at, updated_at, deleted_at;

-- name: AdminSoftDeleteUser :exec
UPDATE users SET deleted_at = ?, updated_at = ?
WHERE id = ? AND deleted_at IS NULL;

-- name: AdminSetUserPasswordHash :exec
UPDATE users
SET password_hash = ?, require_password_change = ?, updated_at = ?
WHERE id = ? AND deleted_at IS NULL;

-- name: ListRoles :many
SELECT id, name, description FROM roles ORDER BY id;

-- name: ListUsersByRole :many
SELECT u.id, u.alias, u.first_name, u.last_name, u.email, u.photo_url,
       u.require_password_change, u.is_admin, u.created_at, u.updated_at, u.deleted_at
FROM users u
JOIN user_roles ur ON ur.user_id = u.id
WHERE ur.role_id = ? AND u.deleted_at IS NULL;

-- name: DeleteUserRole :exec
DELETE FROM user_roles WHERE user_id = ?;

-- name: ListUserSessions :many
SELECT id, user_id, access_token, expires_at, created_at, last_active
FROM sessions
WHERE user_id = ?
ORDER BY created_at DESC, id DESC;

-- name: DeleteUserSession :exec
DELETE FROM sessions WHERE id = ? AND user_id = ?;

-- name: RevokeAllUserSessions :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: ListUserSessionAccessTokens :many
SELECT access_token FROM sessions WHERE user_id = ?;

-- name: GetUserSessionAccessTokenByID :one
SELECT access_token FROM sessions WHERE id = ? AND user_id = ?;

-- name: ListUserTwoFactorDevices :many
SELECT id, user_id, kind, label, created_at
FROM two_factor_devices
WHERE user_id = ? AND deleted_at IS NULL
ORDER BY created_at, id;

-- name: SoftDeleteUserDevice :exec
UPDATE two_factor_devices SET deleted_at = ?
WHERE id = ? AND user_id = ? AND deleted_at IS NULL;

-- name: CountUserDevices :one
SELECT COUNT(*) FROM two_factor_devices WHERE user_id = ? AND deleted_at IS NULL;

-- name: SoftDeleteAllUserDevices :exec
UPDATE two_factor_devices SET deleted_at = ?
WHERE user_id = ? AND deleted_at IS NULL;
