-- name: GetProfileByAlias :one
SELECT id, alias, first_name, last_name, email, photo_url, is_admin, updated_at
FROM users
WHERE alias = ? AND deleted_at IS NULL;

-- name: UpdateProfileFields :one
UPDATE users
SET alias      = COALESCE(?, alias),
    first_name = COALESCE(?, first_name),
    last_name  = COALESCE(?, last_name),
    email      = COALESCE(?, email),
    photo_url  = COALESCE(?, photo_url),
    updated_at = ?
WHERE alias = ? AND deleted_at IS NULL
RETURNING id, alias, first_name, last_name, email, photo_url, is_admin, updated_at;

-- name: GetPasswordHashByAlias :one
SELECT password_hash FROM users WHERE alias = ? AND deleted_at IS NULL;

-- name: UpdatePasswordHashByAlias :exec
UPDATE users SET password_hash = ?, updated_at = ?
WHERE alias = ? AND deleted_at IS NULL;

-- name: ListSessionsByAlias :many
SELECT s.id, s.access_token, s.expires_at, s.created_at, s.last_active
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE u.alias = ?
ORDER BY s.created_at DESC, s.id DESC;

-- name: DeleteSessionByIDAndAlias :exec
DELETE FROM sessions
WHERE sessions.id = ?
  AND sessions.user_id = (SELECT id FROM users WHERE alias = ?);

-- name: DeleteAllSessionsByAlias :exec
DELETE FROM sessions
WHERE user_id = (SELECT id FROM users WHERE alias = ?);

-- name: DeleteNonCurrentSessionsByAlias :exec
DELETE FROM sessions
WHERE user_id = (SELECT id FROM users WHERE alias = ?)
  AND access_token != ?;

-- name: GetSessionAccessTokenByIDAndAlias :one
SELECT s.access_token
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.id = ? AND u.alias = ?;

-- name: ListSessionAccessTokensByAlias :many
SELECT s.access_token
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE u.alias = ?;

-- name: ListSessionAccessTokensExcept :many
SELECT s.access_token
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE u.alias = ? AND s.access_token != ?;

-- name: DeleteTotpEnrollmentsByAlias :exec
DELETE FROM totp_enrollments
WHERE user_id = (SELECT id FROM users WHERE alias = ?);

-- name: CreateTotpEnrollment :one
INSERT INTO totp_enrollments (id, user_id, secret, created_at, expires_at)
SELECT ?, u.id, ?, ?, ?
FROM users u WHERE u.alias = ? AND u.deleted_at IS NULL
RETURNING id, user_id, secret, created_at, expires_at;

-- name: GetActiveTotpEnrollmentByAlias :one
SELECT te.id, te.user_id, te.secret, te.created_at, te.expires_at
FROM totp_enrollments te
JOIN users u ON u.id = te.user_id
WHERE u.alias = ? AND te.expires_at > ?
ORDER BY te.created_at DESC
LIMIT 1;

-- name: GetTotpEnrollmentByID :one
SELECT te.id, te.user_id, te.secret, te.created_at, te.expires_at
FROM totp_enrollments te
JOIN users u ON u.id = te.user_id
WHERE te.id = ? AND u.alias = ? AND te.expires_at > ?;

-- name: DeleteTotpEnrollment :exec
DELETE FROM totp_enrollments WHERE id = ?;

-- name: CreateTwoFactorDevice :one
INSERT INTO two_factor_devices (id, user_id, kind, label, blob, created_at)
SELECT ?, u.id, ?, ?, ?, ?
FROM users u WHERE u.alias = ? AND u.deleted_at IS NULL
RETURNING id, user_id, kind, label, created_at;

-- name: ListTotpDeviceSecretsByUserID :many
SELECT td.id, td.blob
FROM two_factor_devices td
WHERE td.user_id = ? AND td.kind = 'totp' AND td.deleted_at IS NULL;

-- name: ListProfileTwoFactorDevices :many
SELECT td.id, td.kind, td.label, td.created_at
FROM two_factor_devices td
JOIN users u ON u.id = td.user_id
WHERE u.alias = ? AND td.deleted_at IS NULL
ORDER BY td.created_at, td.id;

-- name: DeleteProfileDevice :exec
DELETE FROM two_factor_devices
WHERE two_factor_devices.id = ?
  AND two_factor_devices.deleted_at IS NULL
  AND two_factor_devices.user_id = (SELECT id FROM users WHERE alias = ?);

-- name: ListProfileEngagements :many
SELECT e.id, e.name, e.alias, e.active, em.engagement_role
FROM engagements e
JOIN engagement_members em ON em.engagement_id = e.id
JOIN users u ON u.id = em.user_id
WHERE u.alias = ? AND e.deleted_at IS NULL
ORDER BY e.name;
