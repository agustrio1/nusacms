-- 000011_create_themes (up)
-- Depends on: 000002 (users)
-- theme_settings is created here only (it appears twice in the original spec).

CREATE TABLE themes (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Directory name under themes/. Never a path.
    slug          citext      NOT NULL,
    name          text        NOT NULL,
    version       text        NOT NULL,
    author        text        NOT NULL DEFAULT '',
    description   text        NOT NULL DEFAULT '',
    manifest      jsonb       NOT NULL DEFAULT '{}'::jsonb,
    source        text        NOT NULL DEFAULT 'installed',
    is_active     boolean     NOT NULL DEFAULT false,
    installed_at  timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT themes_slug_key UNIQUE (slug),
    CONSTRAINT themes_slug_check CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT themes_version_check
        CHECK (version ~ '^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$'),
    CONSTRAINT themes_source_check CHECK (source IN ('builtin', 'installed')),
    CONSTRAINT themes_manifest_check CHECK (jsonb_typeof(manifest) = 'object')
);

-- At most one active theme. To switch, deactivate the old one first inside
-- the same transaction (a partial unique index cannot be deferred).
CREATE UNIQUE INDEX themes_single_active_idx ON themes (is_active) WHERE is_active;

CREATE TRIGGER themes_set_updated_at
    BEFORE UPDATE ON themes
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE theme_settings (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    theme_id    uuid        NOT NULL REFERENCES themes (id) ON DELETE CASCADE,
    key         text        NOT NULL,
    value       jsonb       NOT NULL,
    updated_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    updated_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT theme_settings_unique UNIQUE (theme_id, key),
    CONSTRAINT theme_settings_key_check CHECK (key ~ '^[a-z0-9_]+(\.[a-z0-9_]+)*$')
);

CREATE INDEX theme_settings_updated_by_idx
    ON theme_settings (updated_by) WHERE updated_by IS NOT NULL;

CREATE TRIGGER theme_settings_set_updated_at
    BEFORE UPDATE ON theme_settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- History of theme switches. Slugs are snapshots, so history survives deletion.
CREATE TABLE theme_activations (
    id                  bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    theme_id            uuid        REFERENCES themes (id) ON DELETE SET NULL,
    theme_slug          citext      NOT NULL,
    previous_theme_slug citext,
    activated_by        uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX theme_activations_created_at_idx ON theme_activations (created_at DESC);
CREATE INDEX theme_activations_theme_id_idx
    ON theme_activations (theme_id) WHERE theme_id IS NOT NULL;