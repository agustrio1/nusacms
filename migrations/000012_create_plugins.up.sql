-- 000012_create_plugins (up)
-- Depends on: 000002 (users)

CREATE TABLE plugins (
    id                   uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    slug                 citext      NOT NULL,
    name                 text        NOT NULL,
    version              text        NOT NULL,
    author               text        NOT NULL DEFAULT '',
    description          text        NOT NULL DEFAULT '',
    manifest             jsonb       NOT NULL DEFAULT '{}'::jsonb,
    -- builtin = compiled into the binary, installed = uploaded package.
    source               text        NOT NULL DEFAULT 'installed',
    -- trusted = developer extension, untrusted = third-party package.
    trust_level          text        NOT NULL DEFAULT 'untrusted',
    status               text        NOT NULL DEFAULT 'inactive',
    error_message        text,
    -- Capabilities an administrator explicitly approved for this plugin.
    granted_permissions  text[]      NOT NULL DEFAULT '{}',
    installed_at         timestamptz NOT NULL DEFAULT now(),
    activated_at         timestamptz,
    updated_at           timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT plugins_slug_key UNIQUE (slug),
    CONSTRAINT plugins_slug_check CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT plugins_version_check
        CHECK (version ~ '^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$'),
    CONSTRAINT plugins_source_check CHECK (source IN ('builtin', 'installed')),
    CONSTRAINT plugins_trust_level_check CHECK (trust_level IN ('trusted', 'untrusted')),
    CONSTRAINT plugins_status_check CHECK (status IN ('inactive', 'active', 'error')),
    CONSTRAINT plugins_manifest_check CHECK (jsonb_typeof(manifest) = 'object')
);

CREATE INDEX plugins_status_idx ON plugins (status);

CREATE TRIGGER plugins_set_updated_at
    BEFORE UPDATE ON plugins
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE plugin_settings (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    plugin_id   uuid        NOT NULL REFERENCES plugins (id) ON DELETE CASCADE,
    key         text        NOT NULL,
    value       jsonb       NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT plugin_settings_unique UNIQUE (plugin_id, key),
    CONSTRAINT plugin_settings_key_check CHECK (key ~ '^[a-z0-9_]+(\.[a-z0-9_]+)*$')
);

CREATE TRIGGER plugin_settings_set_updated_at
    BEFORE UPDATE ON plugin_settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Declared hook registrations per plugin (action and filter hooks).
CREATE TABLE plugin_hooks (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    plugin_id   uuid        NOT NULL REFERENCES plugins (id) ON DELETE CASCADE,
    hook_type   text        NOT NULL,
    hook_name   text        NOT NULL,
    handler     text        NOT NULL,
    priority    integer     NOT NULL DEFAULT 10,
    is_active   boolean     NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT plugin_hooks_unique UNIQUE (plugin_id, hook_type, hook_name, handler),
    CONSTRAINT plugin_hooks_type_check CHECK (hook_type IN ('action', 'filter')),
    CONSTRAINT plugin_hooks_name_check CHECK (hook_name ~ '^[a-z0-9_.:-]{1,100}$'),
    CONSTRAINT plugin_hooks_handler_check CHECK (handler ~ '^[A-Za-z0-9_.:-]{1,100}$'),
    CONSTRAINT plugin_hooks_priority_check CHECK (priority BETWEEN -1000 AND 1000)
);

CREATE INDEX plugin_hooks_lookup_idx
    ON plugin_hooks (hook_type, hook_name, priority) WHERE is_active;

-- History of plugin lifecycle events. Slug is a snapshot so history survives deletion.
CREATE TABLE plugin_activations (
    id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    plugin_id     uuid        REFERENCES plugins (id) ON DELETE SET NULL,
    plugin_slug   citext      NOT NULL,
    action        text        NOT NULL,
    from_version  text,
    to_version    text,
    performed_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT plugin_activations_action_check
        CHECK (action IN ('installed', 'activated', 'deactivated', 'updated', 'deleted'))
);

CREATE INDEX plugin_activations_created_at_idx ON plugin_activations (created_at DESC);
CREATE INDEX plugin_activations_plugin_id_idx
    ON plugin_activations (plugin_id) WHERE plugin_id IS NOT NULL;