-- 000004_create_rbac (down)
-- WARNING: destroys all roles, permissions and role assignments.

DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS role_permissions;
DROP TABLE IF EXISTS permissions;
DROP TABLE IF EXISTS roles;
DROP FUNCTION IF EXISTS prevent_last_super_admin_removal();
DROP FUNCTION IF EXISTS prevent_system_role_changes();