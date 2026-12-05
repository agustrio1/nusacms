-- name: GetRoleBySlug :one
SELECT * FROM roles WHERE slug = sqlc.arg(slug);

-- name: GetRoleByID :one
SELECT * FROM roles WHERE id = sqlc.arg(id);

-- name: ListRoles :many
SELECT r.*,
       (SELECT count(*) FROM user_roles ur WHERE ur.role_id = r.id) AS member_count
FROM roles r
ORDER BY r.is_system DESC, r.name;

-- name: CreateRole :one
INSERT INTO roles (slug, name, description)
VALUES (sqlc.arg(slug), sqlc.arg(name), sqlc.arg(description))
RETURNING *;

-- name: UpdateRole :one
UPDATE roles
SET name = sqlc.arg(name), description = sqlc.arg(description)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteRole :exec
-- System roles are protected by a database trigger.
DELETE FROM roles WHERE id = sqlc.arg(id);

-- name: ListPermissions :many
SELECT * FROM permissions ORDER BY group_name, key;

-- name: ListRolePermissionKeys :many
SELECT p.key
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE rp.role_id = sqlc.arg(role_id)
ORDER BY p.key;

-- name: AddRolePermission :exec
INSERT INTO role_permissions (role_id, permission_id)
VALUES (sqlc.arg(role_id), sqlc.arg(permission_id))
ON CONFLICT DO NOTHING;

-- name: RemoveRolePermission :exec
DELETE FROM role_permissions
WHERE role_id = sqlc.arg(role_id) AND permission_id = sqlc.arg(permission_id);

-- name: ClearRolePermissions :exec
DELETE FROM role_permissions WHERE role_id = sqlc.arg(role_id);

-- name: AssignRoleToUser :exec
INSERT INTO user_roles (user_id, role_id, assigned_by)
VALUES (sqlc.arg(user_id), sqlc.arg(role_id), sqlc.narg(assigned_by))
ON CONFLICT DO NOTHING;

-- name: RemoveRoleFromUser :exec
-- A trigger blocks removing the last Super Admin.
DELETE FROM user_roles
WHERE user_id = sqlc.arg(user_id) AND role_id = sqlc.arg(role_id);

-- name: ListUserRoles :many
SELECT r.*
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
WHERE ur.user_id = sqlc.arg(user_id)
ORDER BY r.name;

-- name: ListUserPermissionKeys :many
SELECT DISTINCT p.key
FROM user_roles ur
JOIN role_permissions rp ON rp.role_id = ur.role_id
JOIN permissions p ON p.id = rp.permission_id
WHERE ur.user_id = sqlc.arg(user_id)
ORDER BY p.key;

-- name: UserHasPermission :one
SELECT EXISTS (
    SELECT 1
    FROM user_roles ur
    JOIN role_permissions rp ON rp.role_id = ur.role_id
    JOIN permissions p ON p.id = rp.permission_id
    WHERE ur.user_id = sqlc.arg(user_id) AND p.key = sqlc.arg(permission_key)
) AS allowed;

-- name: CountSuperAdmins :one
SELECT count(*)
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
JOIN users u ON u.id = ur.user_id
WHERE r.slug = 'super-admin' AND u.deleted_at IS NULL;

-- name: LockSuperAdminRole :one
-- Call first inside a transaction that changes Super Admin membership, so
-- concurrent changes are serialized (closes the race noted in migration 000004).
SELECT id FROM roles WHERE slug = 'super-admin' FOR UPDATE;