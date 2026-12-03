-- name: GetSettingsConfig :one
SELECT id, content, version, path, pending_reload, updated_at FROM settings_config WHERE id = 1;

-- name: UpdateSettingsConfig :one
UPDATE settings_config
SET content = ?, version = ?, path = ?, pending_reload = 1, updated_at = ?
WHERE id = 1
RETURNING id, content, version, path, pending_reload, updated_at;

-- name: UpsertSettingsConfig :one
INSERT INTO settings_config (id, content, version, path, pending_reload, updated_at)
VALUES (1, ?, ?, ?, 0, ?)
ON CONFLICT (id) DO UPDATE
SET content = EXCLUDED.content, version = EXCLUDED.version, path = EXCLUDED.path,
    updated_at = EXCLUDED.updated_at
RETURNING id, content, version, path, pending_reload, updated_at;

-- name: ClearSettingsConfigPendingReload :exec
UPDATE settings_config SET pending_reload = 0 WHERE id = 1;

-- name: ListSecrets :many
SELECT key, is_set, last_set_at FROM settings_secrets ORDER BY key;

-- name: GetSecret :one
SELECT key, is_set, last_set_at FROM settings_secrets WHERE key = ?;

-- name: UpsertSecret :one
INSERT INTO settings_secrets (key, is_set, last_set_at)
VALUES (?, ?, ?)
ON CONFLICT (key) DO UPDATE SET is_set = EXCLUDED.is_set, last_set_at = EXCLUDED.last_set_at
RETURNING key, is_set, last_set_at;

-- name: GetSecretValue :one
SELECT key, value_encrypted FROM settings_secret_values WHERE key = ?;

-- name: UpsertSecretValue :exec
INSERT INTO settings_secret_values (key, value_encrypted, updated_at)
VALUES (?, ?, ?)
ON CONFLICT (key) DO UPDATE SET value_encrypted = EXCLUDED.value_encrypted,
    updated_at = EXCLUDED.updated_at;

-- name: GetServerSettings :one
SELECT id, http_port, transport, ssl_mode, rate_limit, certificate, updated_at
FROM settings_server WHERE id = 1;

-- name: UpdateServerSettings :one
UPDATE settings_server
SET http_port  = COALESCE(?, http_port),
    transport  = COALESCE(?, transport),
    ssl_mode   = COALESCE(?, ssl_mode),
    rate_limit = COALESCE(?, rate_limit),
    certificate= COALESCE(?, certificate),
    updated_at = ?
WHERE id = 1
RETURNING id, http_port, transport, ssl_mode, rate_limit, certificate, updated_at;

-- name: GetSecurityPolicy :one
SELECT id, lockout_threshold, rate_limit_rps, password_policy, updated_at
FROM settings_security WHERE id = 1;

-- name: UpdateSecurityPolicy :one
UPDATE settings_security
SET lockout_threshold = COALESCE(?, lockout_threshold),
    rate_limit_rps    = COALESCE(?, rate_limit_rps),
    password_policy   = COALESCE(?, password_policy),
    updated_at        = ?
WHERE id = 1
RETURNING id, lockout_threshold, rate_limit_rps, password_policy, updated_at;

-- name: ListSendingProfiles :many
SELECT id, name, from_address, auth_enabled, credential_secret_key,
       dkim_selector, dkim_signing, domain, ehlo_hostname, envelope_from,
       transport_security, created_at, updated_at
FROM sending_profiles WHERE deleted_at IS NULL ORDER BY created_at, id;

-- name: CreateSendingProfile :one
INSERT INTO sending_profiles (id, name, from_address, auth_enabled, credential_secret_key,
    dkim_selector, dkim_signing, domain, ehlo_hostname, envelope_from, transport_security,
    created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id, name, from_address, auth_enabled, credential_secret_key,
          dkim_selector, dkim_signing, domain, ehlo_hostname, envelope_from,
          transport_security, created_at, updated_at;

-- name: GetSendingProfile :one
SELECT id, name, from_address, auth_enabled, credential_secret_key,
       dkim_selector, dkim_signing, domain, ehlo_hostname, envelope_from,
       transport_security, created_at, updated_at
FROM sending_profiles WHERE id = ? AND deleted_at IS NULL;

-- name: UpdateSendingProfile :one
UPDATE sending_profiles
SET name                  = COALESCE(?, name),
    from_address          = COALESCE(?, from_address),
    auth_enabled          = COALESCE(?, auth_enabled),
    credential_secret_key = COALESCE(?, credential_secret_key),
    dkim_selector         = COALESCE(?, dkim_selector),
    dkim_signing          = COALESCE(?, dkim_signing),
    domain                = COALESCE(?, domain),
    ehlo_hostname         = COALESCE(?, ehlo_hostname),
    envelope_from         = COALESCE(?, envelope_from),
    transport_security    = COALESCE(?, transport_security),
    updated_at            = ?
WHERE id = ? AND deleted_at IS NULL
RETURNING id, name, from_address, auth_enabled, credential_secret_key,
          dkim_selector, dkim_signing, domain, ehlo_hostname, envelope_from,
          transport_security, created_at, updated_at;

-- name: SoftDeleteSendingProfile :exec
UPDATE sending_profiles SET deleted_at = ?
WHERE id = ? AND deleted_at IS NULL;
