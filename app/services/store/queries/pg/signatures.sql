-- Signatures catalog (Postgres / kcaddy-mgt only). SQLite has no catalog tables;
-- sqlite.Adapter stubs these Querier methods.

-- name: GetSignatureByKindValue :one
SELECT
  id, kind, value, client_value, verdict, mode, origin,
  first_seen_at, last_seen_at, last_seen_site, seen_count,
  ja4_a, ja4_b, ja4_c, ja4_overridden, ja4_override_header,
  ja4_known_application, ja4_known_library,
  geo_country, geo_subdivision, geo_city, geo_lat, geo_lon, geo_accuracy_km,
  asn, as_org, ua_family, ua_major, ua_os_family, ua_device_family, ua_is_bot_token,
  created_at, updated_at, deleted_at
FROM signatures
WHERE kind = $1 AND value = $2;

-- name: GetSignatureByID :one
SELECT
  id, kind, value, client_value, verdict, mode, origin,
  first_seen_at, last_seen_at, last_seen_site, seen_count,
  ja4_a, ja4_b, ja4_c, ja4_overridden, ja4_override_header,
  ja4_known_application, ja4_known_library,
  geo_country, geo_subdivision, geo_city, geo_lat, geo_lon, geo_accuracy_km,
  asn, as_org, ua_family, ua_major, ua_os_family, ua_device_family, ua_is_bot_token,
  created_at, updated_at, deleted_at
FROM signatures
WHERE id = $1;

-- name: GetLiveSignature :one
SELECT
  s.id, s.kind, s.value, s.client_value, s.verdict, s.mode, s.origin,
  s.first_seen_at, s.last_seen_at, s.last_seen_site, s.seen_count,
  s.ja4_a, s.ja4_b, s.ja4_c, s.ja4_overridden, s.ja4_override_header,
  s.ja4_known_application, s.ja4_known_library,
  s.geo_country, s.geo_subdivision, s.geo_city, s.geo_lat, s.geo_lon, s.geo_accuracy_km,
  s.asn, s.as_org, s.ua_family, s.ua_major, s.ua_os_family, s.ua_device_family, s.ua_is_bot_token,
  s.created_at, s.updated_at, s.deleted_at,
  EXISTS (
    SELECT 1 FROM signature_list_memberships m
    WHERE m.signature_id = s.id AND m.role = 'blacklist'
  ) AS on_blacklist,
  EXISTS (
    SELECT 1 FROM signature_list_memberships m
    WHERE m.signature_id = s.id AND m.role = 'whitelist'
  ) AS on_whitelist
FROM signatures s
WHERE s.id = $1 AND s.deleted_at IS NULL;

-- name: ListLiveSignatures :many
SELECT
  s.id, s.kind, s.value, s.client_value, s.verdict, s.mode, s.origin,
  s.first_seen_at, s.last_seen_at, s.last_seen_site, s.seen_count,
  s.ja4_a, s.ja4_b, s.ja4_c, s.ja4_overridden, s.ja4_override_header,
  s.ja4_known_application, s.ja4_known_library,
  s.geo_country, s.geo_subdivision, s.geo_city, s.geo_lat, s.geo_lon, s.geo_accuracy_km,
  s.asn, s.as_org, s.ua_family, s.ua_major, s.ua_os_family, s.ua_device_family, s.ua_is_bot_token,
  s.created_at, s.updated_at, s.deleted_at,
  EXISTS (
    SELECT 1 FROM signature_list_memberships m
    WHERE m.signature_id = s.id AND m.role = 'blacklist'
  ) AS on_blacklist,
  EXISTS (
    SELECT 1 FROM signature_list_memberships m
    WHERE m.signature_id = s.id AND m.role = 'whitelist'
  ) AS on_whitelist
FROM signatures s
WHERE s.deleted_at IS NULL
  AND (sqlc.narg(kind)::text IS NULL OR s.kind = sqlc.narg(kind))
  AND (sqlc.narg(verdict)::text IS NULL OR s.verdict = sqlc.narg(verdict))
  AND (sqlc.narg(mode)::text IS NULL OR s.mode = sqlc.narg(mode))
  AND (
    sqlc.narg(q)::text IS NULL OR sqlc.narg(q) = ''
    OR s.value ILIKE '%' || sqlc.narg(q) || '%'
  )
  AND (sqlc.narg(last_seen_site)::text IS NULL OR s.last_seen_site = sqlc.narg(last_seen_site))
  AND (sqlc.narg(ja4_a)::text IS NULL OR s.ja4_a = sqlc.narg(ja4_a))
  AND (sqlc.narg(ja4_b)::text IS NULL OR s.ja4_b = sqlc.narg(ja4_b))
  AND (sqlc.narg(ja4_c)::text IS NULL OR s.ja4_c = sqlc.narg(ja4_c))
  AND (
    sqlc.narg(on_blacklist)::boolean IS NULL
    OR EXISTS (
      SELECT 1 FROM signature_list_memberships m
      WHERE m.signature_id = s.id AND m.role = 'blacklist'
    ) = sqlc.narg(on_blacklist)
  )
  AND (
    sqlc.narg(on_whitelist)::boolean IS NULL
    OR EXISTS (
      SELECT 1 FROM signature_list_memberships m
      WHERE m.signature_id = s.id AND m.role = 'whitelist'
    ) = sqlc.narg(on_whitelist)
  )
  AND (
    sqlc.narg(cursor_last_seen_at)::timestamptz IS NULL
    OR s.last_seen_at < sqlc.narg(cursor_last_seen_at)
    OR (s.last_seen_at = sqlc.narg(cursor_last_seen_at) AND s.id < sqlc.narg(cursor_id))
  )
ORDER BY s.last_seen_at DESC, s.id DESC
LIMIT sqlc.arg(page_limit);

-- name: InsertSignature :one
INSERT INTO signatures (
  id, kind, value, client_value, verdict, mode, origin,
  first_seen_at, last_seen_at, last_seen_site, seen_count,
  ja4_a, ja4_b, ja4_c, ja4_overridden, ja4_override_header,
  ja4_known_application, ja4_known_library,
  geo_country, geo_subdivision, geo_city, geo_lat, geo_lon, geo_accuracy_km,
  asn, as_org, ua_family, ua_major, ua_os_family, ua_device_family, ua_is_bot_token,
  created_at, updated_at, deleted_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7,
  $8, $9, $10, $11,
  $12, $13, $14, $15, $16,
  $17, $18,
  $19, $20, $21, $22, $23, $24,
  $25, $26, $27, $28, $29, $30, $31,
  $32, $33, $34
)
RETURNING
  id, kind, value, client_value, verdict, mode, origin,
  first_seen_at, last_seen_at, last_seen_site, seen_count,
  ja4_a, ja4_b, ja4_c, ja4_overridden, ja4_override_header,
  ja4_known_application, ja4_known_library,
  geo_country, geo_subdivision, geo_city, geo_lat, geo_lon, geo_accuracy_km,
  asn, as_org, ua_family, ua_major, ua_os_family, ua_device_family, ua_is_bot_token,
  created_at, updated_at, deleted_at;

-- name: PatchSignatureLabels :one
UPDATE signatures
SET
  verdict = COALESCE(sqlc.narg(verdict), verdict),
  mode = COALESCE(sqlc.narg(mode), mode),
  updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING
  id, kind, value, client_value, verdict, mode, origin,
  first_seen_at, last_seen_at, last_seen_site, seen_count,
  ja4_a, ja4_b, ja4_c, ja4_overridden, ja4_override_header,
  ja4_known_application, ja4_known_library,
  geo_country, geo_subdivision, geo_city, geo_lat, geo_lon, geo_accuracy_km,
  asn, as_org, ua_family, ua_major, ua_os_family, ua_device_family, ua_is_bot_token,
  created_at, updated_at, deleted_at;

-- name: SoftDeleteSignature :exec
UPDATE signatures
SET deleted_at = sqlc.arg(deleted_at), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: RestoreSignature :one
UPDATE signatures
SET
  deleted_at = NULL,
  last_seen_at = sqlc.arg(last_seen_at),
  last_seen_site = sqlc.narg(last_seen_site),
  seen_count = seen_count + 1,
  updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id)
RETURNING
  id, kind, value, client_value, verdict, mode, origin,
  first_seen_at, last_seen_at, last_seen_site, seen_count,
  ja4_a, ja4_b, ja4_c, ja4_overridden, ja4_override_header,
  ja4_known_application, ja4_known_library,
  geo_country, geo_subdivision, geo_city, geo_lat, geo_lon, geo_accuracy_km,
  asn, as_org, ua_family, ua_major, ua_os_family, ua_device_family, ua_is_bot_token,
  created_at, updated_at, deleted_at;

-- name: TouchSignatureSeen :one
UPDATE signatures
SET
  last_seen_at = sqlc.arg(last_seen_at),
  last_seen_site = sqlc.narg(last_seen_site),
  seen_count = seen_count + 1,
  updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING
  id, kind, value, client_value, verdict, mode, origin,
  first_seen_at, last_seen_at, last_seen_site, seen_count,
  ja4_a, ja4_b, ja4_c, ja4_overridden, ja4_override_header,
  ja4_known_application, ja4_known_library,
  geo_country, geo_subdivision, geo_city, geo_lat, geo_lon, geo_accuracy_km,
  asn, as_org, ua_family, ua_major, ua_os_family, ua_device_family, ua_is_bot_token,
  created_at, updated_at, deleted_at;

-- name: ListSignatureListSources :many
SELECT
  id, module_id, kind, target, role, source_type, url, path, format,
  comment_prefix, separator, refresh_interval, if_modified_since, license,
  last_refresh_at, last_error, created_at, updated_at, deleted_at
FROM signature_list_sources
WHERE deleted_at IS NULL
ORDER BY module_id;

-- name: GetSignatureListSource :one
SELECT
  id, module_id, kind, target, role, source_type, url, path, format,
  comment_prefix, separator, refresh_interval, if_modified_since, license,
  last_refresh_at, last_error, created_at, updated_at, deleted_at
FROM signature_list_sources
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetSignatureListSourceByModuleID :one
SELECT
  id, module_id, kind, target, role, source_type, url, path, format,
  comment_prefix, separator, refresh_interval, if_modified_since, license,
  last_refresh_at, last_error, created_at, updated_at, deleted_at
FROM signature_list_sources
WHERE module_id = $1;

-- name: InsertSignatureListSource :one
INSERT INTO signature_list_sources (
  id, module_id, kind, target, role, source_type, url, path, format,
  comment_prefix, separator, refresh_interval, if_modified_since, license,
  last_refresh_at, last_error, created_at, updated_at, deleted_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9,
  $10, $11, $12, $13, $14,
  $15, $16, $17, $18, $19
)
RETURNING
  id, module_id, kind, target, role, source_type, url, path, format,
  comment_prefix, separator, refresh_interval, if_modified_since, license,
  last_refresh_at, last_error, created_at, updated_at, deleted_at;

-- name: UpdateSignatureListSource :one
UPDATE signature_list_sources
SET
  kind = sqlc.arg(kind),
  target = sqlc.arg(target),
  role = sqlc.arg(role),
  source_type = sqlc.arg(source_type),
  url = sqlc.narg(url),
  path = sqlc.narg(path),
  format = sqlc.narg(format),
  comment_prefix = sqlc.narg(comment_prefix),
  separator = sqlc.narg(separator),
  refresh_interval = sqlc.narg(refresh_interval),
  if_modified_since = sqlc.arg(if_modified_since),
  license = sqlc.narg(license),
  updated_at = sqlc.arg(updated_at),
  deleted_at = NULL
WHERE module_id = sqlc.arg(module_id)
RETURNING
  id, module_id, kind, target, role, source_type, url, path, format,
  comment_prefix, separator, refresh_interval, if_modified_since, license,
  last_refresh_at, last_error, created_at, updated_at, deleted_at;

-- name: SoftDeleteSignatureListSource :exec
UPDATE signature_list_sources
SET deleted_at = sqlc.arg(deleted_at), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: TouchSignatureListSourceRefresh :one
UPDATE signature_list_sources
SET
  last_refresh_at = sqlc.narg(last_refresh_at),
  last_error = sqlc.narg(last_error),
  updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING
  id, module_id, kind, target, role, source_type, url, path, format,
  comment_prefix, separator, refresh_interval, if_modified_since, license,
  last_refresh_at, last_error, created_at, updated_at, deleted_at;

-- name: ListSignatureMemberships :many
SELECT signature_id, source_id, role, created_at
FROM signature_list_memberships
WHERE signature_id = $1
ORDER BY created_at, source_id;

-- name: ListSignatureMembershipsBySource :many
SELECT signature_id, source_id, role, created_at
FROM signature_list_memberships
WHERE source_id = $1
ORDER BY created_at, signature_id;

-- name: UpsertSignatureMembership :exec
INSERT INTO signature_list_memberships (signature_id, source_id, role, created_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (signature_id, source_id) DO UPDATE SET role = EXCLUDED.role;

-- name: DeleteSignatureMembership :exec
DELETE FROM signature_list_memberships
WHERE signature_id = $1 AND source_id = $2;

-- name: ListBlockSetCandidates :many
SELECT
  s.kind,
  s.value,
  s.verdict,
  s.origin,
  s.last_seen_at,
  EXISTS (
    SELECT 1 FROM signature_list_memberships m
    WHERE m.signature_id = s.id AND m.role = 'blacklist'
  ) AS on_blacklist,
  EXISTS (
    SELECT 1 FROM signature_list_memberships m
    WHERE m.signature_id = s.id AND m.role = 'whitelist'
  ) AS on_whitelist
FROM signatures s
WHERE s.deleted_at IS NULL
  AND (
    s.verdict = 'bad'
    OR EXISTS (
      SELECT 1 FROM signature_list_memberships m
      WHERE m.signature_id = s.id
    )
  );

-- name: InsertSignatureEvent :one
INSERT INTO signature_events (
  id, signature_id, kind, value, verdict, previous_verdict, origin,
  site, path, occurred_at, created_at, deleted_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7,
  $8, $9, $10, $11, $12
)
RETURNING
  id, signature_id, kind, value, verdict, previous_verdict, origin,
  site, path, occurred_at, created_at, deleted_at;

-- name: ListSignatureEvents :many
SELECT
  id, signature_id, kind, value, verdict, previous_verdict, origin,
  site, path, occurred_at, created_at, deleted_at
FROM signature_events
WHERE signature_id = sqlc.arg(signature_id)
  AND deleted_at IS NULL
  AND (
    sqlc.narg(cursor_occurred_at)::timestamptz IS NULL
    OR occurred_at < sqlc.narg(cursor_occurred_at)
    OR (occurred_at = sqlc.narg(cursor_occurred_at) AND id < sqlc.narg(cursor_id))
  )
ORDER BY occurred_at DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: StampSignatureOrigin :exec
UPDATE signatures
SET origin = sqlc.arg(origin), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: SetSignatureVerdictBad :one
UPDATE signatures
SET verdict = 'bad', updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING
  id, kind, value, client_value, verdict, mode, origin,
  first_seen_at, last_seen_at, last_seen_site, seen_count,
  ja4_a, ja4_b, ja4_c, ja4_overridden, ja4_override_header,
  ja4_known_application, ja4_known_library,
  geo_country, geo_subdivision, geo_city, geo_lat, geo_lon, geo_accuracy_km,
  asn, as_org, ua_family, ua_major, ua_os_family, ua_device_family, ua_is_bot_token,
  created_at, updated_at, deleted_at;

-- name: GetSignatureTailCursor :one
SELECT site, inode, byte_offset, last_line_at, updated_at
FROM signature_tail_cursors
WHERE site = $1;

-- name: ListSignatureTailCursors :many
SELECT site, inode, byte_offset, last_line_at, updated_at
FROM signature_tail_cursors
ORDER BY site;

-- name: UpsertSignatureTailCursor :one
INSERT INTO signature_tail_cursors (site, inode, byte_offset, last_line_at, updated_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (site) DO UPDATE SET
  inode = EXCLUDED.inode,
  byte_offset = EXCLUDED.byte_offset,
  last_line_at = EXCLUDED.last_line_at,
  updated_at = EXCLUDED.updated_at
RETURNING site, inode, byte_offset, last_line_at, updated_at;

-- name: SoftDeleteAgedGoodSignatures :execrows
UPDATE signatures
SET deleted_at = sqlc.arg(deleted_at), updated_at = sqlc.arg(updated_at)
WHERE deleted_at IS NULL
  AND verdict = 'good'
  AND origin IN ('ingest', 'honeypot')
  AND last_seen_at < sqlc.arg(before)
  AND NOT EXISTS (
    SELECT 1 FROM signature_list_memberships m
    WHERE m.signature_id = signatures.id
  );

-- name: SoftDeleteAgedHoneypotOverflow :execrows
UPDATE signatures AS overflow
SET deleted_at = sqlc.arg(deleted_at), updated_at = sqlc.arg(updated_at)
WHERE overflow.deleted_at IS NULL
  AND overflow.origin = 'honeypot'
  AND overflow.kind = sqlc.arg(kind)
  AND overflow.id NOT IN (
    SELECT keep.id
    FROM (
      SELECT id
      FROM signatures
      WHERE deleted_at IS NULL
        AND origin = 'honeypot'
        AND kind = sqlc.arg(kind)
      ORDER BY last_seen_at DESC, id DESC
      LIMIT sqlc.arg(kind_cap)
    ) keep
  );

-- name: SoftDeleteAgedSignatureEvents :execrows
UPDATE signature_events
SET deleted_at = sqlc.arg(deleted_at)
WHERE deleted_at IS NULL
  AND occurred_at < sqlc.arg(before);

