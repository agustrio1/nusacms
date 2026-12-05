-- 000016_seed_baseline (up)
-- Depends on: 000004 (RBAC), 000010 (widget_areas), 000013 (settings)
-- Idempotent: safe to re-run. The first administrator is NOT created here
-- (it needs password hashing; added in Phase 3).

INSERT INTO permissions (key, group_name, description) VALUES
    ('dashboard.view',      'dashboard',  'View the dashboard'),
    ('posts.view',          'posts',      'View all posts in the admin, including other authors'),
    ('posts.create',        'posts',      'Create posts'),
    ('posts.edit',          'posts',      'Edit any post'),
    ('posts.edit_own',      'posts',      'Edit own posts'),
    ('posts.publish',       'posts',      'Publish any post'),
    ('posts.publish_own',   'posts',      'Publish own posts'),
    ('posts.delete',        'posts',      'Move any post to trash'),
    ('posts.delete_own',    'posts',      'Move own posts to trash'),
    ('posts.restore',       'posts',      'Restore or permanently delete trashed posts'),
    ('pages.view',          'pages',      'View all pages in the admin'),
    ('pages.create',        'pages',      'Create pages'),
    ('pages.edit',          'pages',      'Edit pages'),
    ('pages.publish',       'pages',      'Publish pages'),
    ('pages.delete',        'pages',      'Move pages to trash'),
    ('pages.manage',        'pages',      'Full control over pages: hierarchy, order, templates'),
    ('categories.manage',   'taxonomy',   'Manage categories'),
    ('tags.manage',         'taxonomy',   'Manage tags'),
    ('media.view',          'media',      'View the whole media library'),
    ('media.upload',        'media',      'Upload media'),
    ('media.edit',          'media',      'Edit media metadata'),
    ('media.delete',        'media',      'Delete media'),
    ('comments.moderate',   'comments',   'Approve, reject, spam and trash comments'),
    ('users.view',          'users',      'View the user list'),
    ('users.manage',        'users',      'Create, edit and delete users'),
    ('roles.manage',        'roles',      'Manage roles and permissions'),
    ('plugins.manage',      'plugins',    'Install, activate and configure plugins'),
    ('themes.manage',       'appearance', 'Install, activate and delete themes'),
    ('appearance.customize','appearance', 'Use the customizer and site identity'),
    ('menus.manage',        'appearance', 'Manage navigation menus'),
    ('widgets.manage',      'appearance', 'Manage widgets'),
    ('tools.import',        'tools',      'Import content'),
    ('tools.export',        'tools',      'Export content'),
    ('tools.backup',        'tools',      'Create database backups'),
    ('settings.manage',     'settings',   'Change site settings'),
    ('seo.manage',          'seo',        'Manage SEO settings and redirects'),
    ('audit.view',          'system',     'View audit logs'),
    ('logs.view',           'system',     'View activity and error logs'),
    ('system.health',       'system',     'View system health'),
    ('api.manage',          'api',        'Manage API tokens'),
    ('webhooks.manage',     'api',        'Manage webhooks')
ON CONFLICT (key) DO NOTHING;

INSERT INTO roles (slug, name, description, is_system) VALUES
    ('super-admin',   'Super Admin',   'Full, protected access to everything', true),
    ('administrator', 'Administrator', 'Manages the site, except roles and permissions', true),
    ('editor',        'Editor',        'Manages all content and comments', true),
    ('author',        'Author',        'Writes and publishes own posts', true),
    ('contributor',   'Contributor',   'Writes own posts but cannot publish', true),
    ('subscriber',    'Subscriber',    'Can only manage own profile', true)
ON CONFLICT (slug) DO NOTHING;

-- Super Admin: every permission.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.slug = 'super-admin'
ON CONFLICT DO NOTHING;

-- Administrator: every permission except roles.manage.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.slug = 'administrator' AND p.key <> 'roles.manage'
ON CONFLICT DO NOTHING;

-- Editor, Author, Contributor. Subscriber intentionally has no permissions.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM (VALUES
    ('editor', 'dashboard.view'),
    ('editor', 'posts.view'),
    ('editor', 'posts.create'),
    ('editor', 'posts.edit'),
    ('editor', 'posts.edit_own'),
    ('editor', 'posts.publish'),
    ('editor', 'posts.publish_own'),
    ('editor', 'posts.delete'),
    ('editor', 'posts.delete_own'),
    ('editor', 'posts.restore'),
    ('editor', 'pages.view'),
    ('editor', 'pages.create'),
    ('editor', 'pages.edit'),
    ('editor', 'pages.publish'),
    ('editor', 'pages.delete'),
    ('editor', 'categories.manage'),
    ('editor', 'tags.manage'),
    ('editor', 'media.view'),
    ('editor', 'media.upload'),
    ('editor', 'media.edit'),
    ('editor', 'media.delete'),
    ('editor', 'comments.moderate'),
    ('author', 'dashboard.view'),
    ('author', 'posts.create'),
    ('author', 'posts.edit_own'),
    ('author', 'posts.publish_own'),
    ('author', 'posts.delete_own'),
    ('author', 'media.upload'),
    ('contributor', 'dashboard.view'),
    ('contributor', 'posts.create'),
    ('contributor', 'posts.edit_own'),
    ('contributor', 'posts.delete_own')
) AS m (role_slug, perm_key)
JOIN roles r ON r.slug = m.role_slug
JOIN permissions p ON p.key = m.perm_key
ON CONFLICT DO NOTHING;

INSERT INTO widget_areas (slug, name, description, is_custom) VALUES
    ('sidebar', 'Sidebar', 'Main sidebar', false),
    ('footer',  'Footer',  'Footer widgets', false),
    ('header',  'Header',  'Header widgets', false)
ON CONFLICT (slug) DO NOTHING;

INSERT INTO settings (key, value, group_name, is_public) VALUES
    ('site.title',                  to_jsonb('NusaCMS'::text),                    'general',    true),
    ('site.tagline',                to_jsonb('Just another NusaCMS site'::text),  'general',    true),
    ('site.language',               to_jsonb('id'::text),                         'general',    true),
    ('site.timezone',               to_jsonb('Asia/Jakarta'::text),               'general',    false),
    ('reading.homepage_type',       to_jsonb('latest_posts'::text),               'reading',    true),
    ('reading.posts_per_page',      to_jsonb(10),                                 'reading',    true),
    ('discussion.comments_enabled', to_jsonb(true),                               'discussion', true),
    ('discussion.guest_comments',   to_jsonb(true),                               'discussion', true),
    ('discussion.require_registration', to_jsonb(false),                          'discussion', true),
    ('discussion.require_approval', to_jsonb(true),                               'discussion', false),
    ('discussion.max_depth',        to_jsonb(3),                                  'discussion', true),
    ('media.max_upload_mb',         to_jsonb(10),                                 'media',      false),
    ('permalinks.post_structure',   to_jsonb('/posts/{slug}'::text),              'permalinks', true),
    ('auth.registration_enabled',   to_jsonb(false),                              'auth',       true),
    ('auth.default_role',           to_jsonb('subscriber'::text),                 'auth',       false),
    ('seo.noindex_site',            to_jsonb(false),                              'seo',        true)
ON CONFLICT (key) DO NOTHING;