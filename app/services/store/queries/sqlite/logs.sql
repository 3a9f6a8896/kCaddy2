-- events is append-only: only INSERT and SELECT queries here (P5)

-- name: InsertEvent :one
INSERT INTO events (
    id, category, type, severity, payload, target, authenticated,
    actor_user_id, actor_alias, actor_session_id, session_label, occurred_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id, category, type, severity, payload, target, authenticated,
    actor_user_id, actor_alias, actor_session_id, session_label, occurred_at;

-- name: InsertWeblog :one
INSERT INTO weblogs (
    id, method, path, status_code, duration_ms, ip, request_headers,
    user_id, user_alias, session_id, session_label, authenticated, occurred_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id, method, path, status_code, duration_ms, ip, request_headers,
    user_id, user_alias, session_id, session_label, authenticated, occurred_at;

-- name: ListWebhooksByCategory :many
SELECT id, event_category, target_url, active, secret_key, created_at, updated_at
FROM webhooks
WHERE deleted_at IS NULL AND active = 1 AND event_category = ?;

-- name: ListEvents :many
SELECT e.id, e.category, e.type, e.severity, e.payload, e.target, e.authenticated,
    e.actor_user_id, e.actor_alias, e.actor_session_id, e.session_label, e.occurred_at
FROM events e
LEFT JOIN event_suppressions es ON es.event_id = e.id
WHERE es.event_id IS NULL
ORDER BY e.occurred_at DESC, e.id DESC;

-- name: ListEventsPage :many
SELECT e.id, e.category, e.type, e.severity, e.payload, e.target, e.authenticated,
    e.actor_user_id, e.actor_alias, e.actor_session_id, e.session_label, e.occurred_at
FROM events e
LEFT JOIN event_suppressions es ON es.event_id = e.id
WHERE es.event_id IS NULL
  AND (
    sqlc.narg(cursor_occurred_at) IS NULL
    OR e.occurred_at < sqlc.narg(cursor_occurred_at)
    OR (e.occurred_at = sqlc.narg(cursor_occurred_at) AND e.id < sqlc.narg(cursor_id))
  )
  AND (
    sqlc.narg(filter) IS NULL OR sqlc.narg(filter) = ''
    OR e.category LIKE '%' || sqlc.narg(filter) || '%'
    OR COALESCE(e.type, '') LIKE '%' || sqlc.narg(filter) || '%'
    OR COALESCE(e.target, '') LIKE '%' || sqlc.narg(filter) || '%'
    OR COALESCE(e.actor_alias, '') LIKE '%' || sqlc.narg(filter) || '%'
  )
  AND (
    sqlc.arg(actor_user_ids) = '[]'
    OR e.actor_user_id IN (SELECT value FROM json_each(sqlc.arg(actor_user_ids)))
  )
ORDER BY e.occurred_at DESC, e.id DESC
LIMIT sqlc.arg(page_limit);

-- name: GetEvent :one
SELECT e.id, e.category, e.type, e.severity, e.payload, e.target, e.authenticated,
    e.actor_user_id, e.actor_alias, e.actor_session_id, e.session_label, e.occurred_at
FROM events e
LEFT JOIN event_suppressions es ON es.event_id = e.id
WHERE e.id = ? AND es.event_id IS NULL;

-- name: InsertEventSuppression :exec
INSERT INTO event_suppressions (event_id, deleted_at, deleted_by)
VALUES (?, ?, ?)
ON CONFLICT (event_id) DO NOTHING;

-- name: InsertEventSuppressions :exec
INSERT INTO event_suppressions (event_id, deleted_at, deleted_by)
SELECT value, ?, ?
FROM json_each(?)
ON CONFLICT (event_id) DO NOTHING;

-- name: ListWeblogs :many
SELECT id, method, path, status_code, duration_ms, ip, request_headers,
    user_id, user_alias, session_id, session_label, authenticated, occurred_at
FROM weblogs WHERE deleted_at IS NULL ORDER BY occurred_at DESC, id DESC;

-- name: ListWeblogsPage :many
SELECT id, method, path, status_code, duration_ms, ip, request_headers,
    user_id, user_alias, session_id, session_label, authenticated, occurred_at
FROM weblogs
WHERE deleted_at IS NULL
  AND (
    sqlc.narg(cursor_occurred_at) IS NULL
    OR occurred_at < sqlc.narg(cursor_occurred_at)
    OR (occurred_at = sqlc.narg(cursor_occurred_at) AND id < sqlc.narg(cursor_id))
  )
  AND (
    sqlc.narg(filter) IS NULL OR sqlc.narg(filter) = ''
    OR method LIKE '%' || sqlc.narg(filter) || '%'
    OR path LIKE '%' || sqlc.narg(filter) || '%'
    OR COALESCE(user_alias, '') LIKE '%' || sqlc.narg(filter) || '%'
  )
  AND (
    sqlc.arg(actor_user_ids) = '[]'
    OR user_id IN (SELECT value FROM json_each(sqlc.arg(actor_user_ids)))
  )
ORDER BY occurred_at DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: GetWeblog :one
SELECT id, method, path, status_code, duration_ms, ip, request_headers,
    user_id, user_alias, session_id, session_label, authenticated, occurred_at
FROM weblogs WHERE id = ? AND deleted_at IS NULL;

-- name: SoftDeleteWeblog :exec
UPDATE weblogs SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL;

-- name: SoftDeleteWeblogs :exec
UPDATE weblogs SET deleted_at = ?
WHERE id IN (SELECT value FROM json_each(?))
  AND deleted_at IS NULL;

-- name: ListWebhooks :many
SELECT id, event_category, target_url, active, secret_key, created_at, updated_at
FROM webhooks WHERE deleted_at IS NULL ORDER BY created_at, id;

-- name: CreateWebhook :one
INSERT INTO webhooks (id, event_category, target_url, active, secret_key, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id, event_category, target_url, active, secret_key, created_at, updated_at;

-- name: GetWebhook :one
SELECT id, event_category, target_url, active, secret_key, created_at, updated_at
FROM webhooks WHERE id = ? AND deleted_at IS NULL;

-- name: UpdateWebhook :one
UPDATE webhooks
SET event_category = COALESCE(?, event_category),
    target_url     = COALESCE(?, target_url),
    active         = COALESCE(?, active),
    updated_at     = ?
WHERE id = ? AND deleted_at IS NULL
RETURNING id, event_category, target_url, active, secret_key, created_at, updated_at;

-- name: SoftDeleteWebhook :exec
UPDATE webhooks SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL;

-- name: CountEventsTotal :one
SELECT COUNT(*) AS count
FROM events e
LEFT JOIN event_suppressions es ON es.event_id = e.id
WHERE es.event_id IS NULL;

-- name: CountEventsSince :one
SELECT COUNT(*) AS count
FROM events e
LEFT JOIN event_suppressions es ON es.event_id = e.id
WHERE es.event_id IS NULL AND e.occurred_at > ?;

-- name: CountWeblogsTotal :one
SELECT COUNT(*) AS count FROM weblogs WHERE deleted_at IS NULL;

-- name: CountWeblogsSince :one
SELECT COUNT(*) AS count FROM weblogs WHERE deleted_at IS NULL AND occurred_at > ?;

-- name: CountWebhooksActive :one
SELECT COUNT(*) AS count FROM webhooks WHERE deleted_at IS NULL;

-- name: GetTabSeen :one
SELECT seen_at FROM user_tab_seen WHERE user_id = ? AND topic = ?;

-- name: UpsertTabSeen :exec
INSERT INTO user_tab_seen (user_id, topic, seen_at)
VALUES (?, ?, ?)
ON CONFLICT (user_id, topic) DO UPDATE SET seen_at = EXCLUDED.seen_at;
