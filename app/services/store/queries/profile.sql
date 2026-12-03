-- name: GetProfileByAlias :one
SELECT id, alias, first_name, last_name, email, photo_url, is_admin, updated_at
FROM users
WHERE alias = $1 AND deleted_at IS NULL;

-- name: UpdateProfileFields :one
UPDATE users
SET alias      = COALESCE($2, alias),
    first_name = COALESCE($3, first_name),
    last_name  = COALESCE($4, last_name),
    email      = COALESCE($5, email),
    photo_url  = COALESCE($6, photo_url),
    updated_at = sqlc.arg(updated_at)
WHERE alias = $1 AND deleted_at IS NULL
RETURNING id, alias, first_name, last_name, email, photo_url, is_admin, updated_at;

-- name: GetPasswordHashByAlias :one
SELECT password_hash FROM users WHERE alias = $1 AND deleted_at IS NULL;

-- name: UpdatePasswordHashByAlias :exec
UPDATE users SET password_hash = $2, updated_at = sqlc.arg(updated_at)
WHERE alias = $1 AND deleted_at IS NULL;

-- name: ListSessionsByAlias :many
SELECT s.id, s.access_token, s.expires_at, s.created_at, s.last_active
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE u.alias = $1
ORDER BY s.created_at DESC, s.id DESC;

-- name: DeleteSessionByIDAndAlias :exec
DELETE FROM sessions s
USING users u
WHERE s.id = $1 AND u.alias = $2 AND s.user_id = u.id;

-- name: DeleteAllSessionsByAlias :exec
DELETE FROM sessions s
USING users u
WHERE u.alias = $1 AND s.user_id = u.id;

-- name: DeleteNonCurrentSessionsByAlias :exec
DELETE FROM sessions s
USING users u
WHERE u.alias = $1 AND s.user_id = u.id AND s.access_token != $2;

-- name: GetSessionAccessTokenByIDAndAlias :one
SELECT s.access_token
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.id = $1 AND u.alias = $2;

-- name: ListSessionAccessTokensByAlias :many
SELECT s.access_token
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE u.alias = $1;

-- name: ListSessionAccessTokensExcept :many
SELECT s.access_token
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE u.alias = $1 AND s.access_token != $2;

-- name: DeleteTotpEnrollmentsByAlias :exec
DELETE FROM totp_enrollments te
USING users u
WHERE te.user_id = u.id AND u.alias = $1;

-- name: CreateTotpEnrollment :one
INSERT INTO totp_enrollments (id, user_id, secret, created_at, expires_at)
SELECT $1, u.id, $2, sqlc.arg(created_at), sqlc.arg(expires_at)
FROM users u WHERE u.alias = $3 AND u.deleted_at IS NULL
RETURNING id, user_id, secret, created_at, expires_at;

-- name: GetActiveTotpEnrollmentByAlias :one
SELECT te.id, te.user_id, te.secret, te.created_at, te.expires_at
FROM totp_enrollments te
JOIN users u ON u.id = te.user_id
WHERE u.alias = $1 AND te.expires_at > sqlc.arg(now)
ORDER BY te.created_at DESC
LIMIT 1;

-- name: GetTotpEnrollmentByID :one
SELECT te.id, te.user_id, te.secret, te.created_at, te.expires_at
FROM totp_enrollments te
JOIN users u ON u.id = te.user_id
WHERE te.id = $1 AND u.alias = $2 AND te.expires_at > sqlc.arg(now);

-- name: DeleteTotpEnrollment :exec
DELETE FROM totp_enrollments WHERE id = $1;

-- name: CreateTwoFactorDevice :one
INSERT INTO two_factor_devices (id, user_id, kind, label, blob, created_at)
SELECT sqlc.arg(id), u.id, $2, $3, $4, sqlc.arg(created_at)
FROM users u WHERE u.alias = $1 AND u.deleted_at IS NULL
RETURNING id, user_id, kind, label, created_at;

-- name: ListTotpDeviceSecretsByUserID :many
SELECT td.id, td.blob
FROM two_factor_devices td
WHERE td.user_id = $1 AND td.kind = 'totp' AND td.deleted_at IS NULL;

-- name: ListProfileTwoFactorDevices :many
SELECT td.id, td.kind, td.label, td.created_at
FROM two_factor_devices td
JOIN users u ON u.id = td.user_id
WHERE u.alias = $1 AND td.deleted_at IS NULL
ORDER BY td.created_at, td.id;

-- name: DeleteProfileDevice :exec
DELETE FROM two_factor_devices td
USING users u
WHERE td.id = $1 AND u.alias = $2 AND td.user_id = u.id AND td.deleted_at IS NULL;

-- name: ListProfileEngagements :many
SELECT e.id, e.name, e.alias, e.active, em.engagement_role
FROM engagements e
JOIN engagement_members em ON em.engagement_id = e.id
JOIN users u ON u.id = em.user_id
WHERE u.alias = $1 AND e.deleted_at IS NULL
ORDER BY e.name;
