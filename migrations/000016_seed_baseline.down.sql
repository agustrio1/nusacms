-- 000016_seed_baseline (down)
-- WARNING: removes the seeded roles, permissions, widget areas and settings
-- (including any edits made to those settings). It FAILS on purpose if any
-- user is still assigned to one of the system roles (user_roles uses
-- ON DELETE RESTRICT); reassign those users first.

DELETE FROM settings
WHERE group_name IN ('general', 'reading', 'discussion', 'media', 'permalinks', 'auth', 'seo');

DELETE FROM widget_areas
WHERE slug IN ('sidebar', 'footer', 'header') AND NOT is_custom;

DELETE FROM role_permissions
WHERE role_id IN (SELECT id FROM roles WHERE is_system);

-- The protection trigger blocks deleting system roles; lift it only for this
-- statement. Requires table ownership (the postgres user has it).
ALTER TABLE roles DISABLE TRIGGER roles_protect_system;
DELETE FROM roles
WHERE slug IN ('super-admin', 'administrator', 'editor', 'author', 'contributor', 'subscriber')
  AND is_system;
ALTER TABLE roles ENABLE TRIGGER roles_protect_system;

DELETE FROM permissions;