-- name: ListEngagements :many
SELECT id, name, alias, active, customer_name, physical_address,
       contact_name, contact_email, contact_phone, description,
       created_by, created_at, updated_at
FROM engagements WHERE deleted_at IS NULL ORDER BY created_at, id;

-- name: ListEngagementsForBackup :many
SELECT id, name, alias, active, customer_name, physical_address,
       contact_name, contact_email, contact_phone, description, created_by
FROM engagements WHERE deleted_at IS NULL ORDER BY created_at, id;

-- name: UpsertBackupEngagement :exec
INSERT INTO engagements (id, name, alias, active, customer_name, physical_address,
    contact_name, contact_email, contact_phone, description, created_by,
    created_at, updated_at, deleted_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    alias = EXCLUDED.alias,
    active = EXCLUDED.active,
    customer_name = COALESCE(EXCLUDED.customer_name, engagements.customer_name),
    physical_address = COALESCE(EXCLUDED.physical_address, engagements.physical_address),
    contact_name = COALESCE(EXCLUDED.contact_name, engagements.contact_name),
    contact_email = COALESCE(EXCLUDED.contact_email, engagements.contact_email),
    contact_phone = COALESCE(EXCLUDED.contact_phone, engagements.contact_phone),
    description = COALESCE(EXCLUDED.description, engagements.description),
    updated_at = EXCLUDED.updated_at,
    deleted_at = NULL;

-- name: CreateEngagement :one
INSERT INTO engagements (id, name, alias, active, customer_name, physical_address,
    contact_name, contact_email, contact_phone, description, created_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id, name, alias, active, customer_name, physical_address,
          contact_name, contact_email, contact_phone, description,
          created_by, created_at, updated_at;

-- name: GetEngagement :one
SELECT id, name, alias, active, customer_name, physical_address,
       contact_name, contact_email, contact_phone, description,
       created_by, created_at, updated_at
FROM engagements WHERE id = ? AND deleted_at IS NULL;

-- name: GetEngagementByAlias :one
SELECT id, name, alias, active, customer_name, physical_address,
       contact_name, contact_email, contact_phone, description,
       created_by, created_at, updated_at
FROM engagements WHERE alias = ? AND deleted_at IS NULL;

-- name: UpdateEngagement :one
UPDATE engagements
SET name             = COALESCE(?, name),
    alias            = COALESCE(?, alias),
    active           = COALESCE(?, active),
    customer_name    = COALESCE(?, customer_name),
    physical_address = COALESCE(?, physical_address),
    contact_name     = COALESCE(?, contact_name),
    contact_email    = COALESCE(?, contact_email),
    contact_phone    = COALESCE(?, contact_phone),
    description      = COALESCE(?, description),
    updated_at       = ?
WHERE id = ? AND deleted_at IS NULL
RETURNING id, name, alias, active, customer_name, physical_address,
          contact_name, contact_email, contact_phone, description,
          created_by, created_at, updated_at;

-- name: SoftDeleteEngagement :exec
UPDATE engagements SET deleted_at = ?, updated_at = ?
WHERE id = ? AND deleted_at IS NULL;

-- name: SoftDeleteEngagements :exec
UPDATE engagements SET deleted_at = ?, updated_at = ?
WHERE id IN (SELECT value FROM json_each(?))
  AND deleted_at IS NULL;

-- name: ListEngagementMembers :many
SELECT em.user_id, em.engagement_role, u.alias
FROM engagement_members em
JOIN users u ON u.id = em.user_id
WHERE em.engagement_id = ?;

-- name: UpsertEngagementMember :exec
INSERT INTO engagement_members (engagement_id, user_id, engagement_role)
VALUES (?, ?, ?)
ON CONFLICT (engagement_id, user_id) DO UPDATE SET engagement_role = EXCLUDED.engagement_role;

-- name: RemoveEngagementMember :exec
DELETE FROM engagement_members WHERE engagement_id = ? AND user_id = ?;
