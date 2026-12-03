-- name: ListMgmtLogs :many
SELECT
  id, method, path, querystring, user_agent, remote_ip, referrer,
  header_count, ja4, site, site_group, status_code, duration_ms,
  headers_sample, tags, request_id, bytes_in, bytes_out, tls_version, host,
  occurred_at, created_at, deleted_at
FROM mgmt_logs
WHERE deleted_at IS NULL
ORDER BY occurred_at DESC
LIMIT $1;

-- name: GetMgmtLog :one
SELECT
  id, method, path, querystring, user_agent, remote_ip, referrer,
  header_count, ja4, site, site_group, status_code, duration_ms,
  headers_sample, tags, request_id, bytes_in, bytes_out, tls_version, host,
  occurred_at, created_at, deleted_at
FROM mgmt_logs
WHERE id = $1 AND deleted_at IS NULL;

-- name: InsertMgmtLog :one
INSERT INTO mgmt_logs (
  id, method, path, querystring, user_agent, remote_ip, referrer,
  header_count, ja4, site, site_group, status_code, duration_ms,
  headers_sample, tags, request_id, bytes_in, bytes_out, tls_version, host,
  occurred_at, created_at, deleted_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7,
  $8, $9, $10, $11, $12, $13,
  $14, $15, $16, $17, $18, $19, $20,
  $21, $22, $23
)
RETURNING
  id, method, path, querystring, user_agent, remote_ip, referrer,
  header_count, ja4, site, site_group, status_code, duration_ms,
  headers_sample, tags, request_id, bytes_in, bytes_out, tls_version, host,
  occurred_at, created_at, deleted_at;
