-- 000013_create_settings (up)
-- Depends on: 000002 (users)

CREATE TABLE settings (
    key         text        PRIMARY KEY,
    value       jsonb       NOT NULL,
    group_name  text        NOT NULL,
    -- Public settings may be exposed to themes and the REST API.
    is_public   boolean     NOT NULL DEFAULT false,
    -- Secret values must be masked in the UI and in audit logs.
    is_secret   boolean     NOT NULL DEFAULT false,
    updated_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    updated_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT settings_key_check CHECK (key ~ '^[a-z0-9_]+(\.[a-z0-9_]+)+$'),
    CONSTRAINT settings_visibility_check CHECK (NOT (is_public AND is_secret))
);

CREATE INDEX settings_group_name_idx ON settings (group_name);

CREATE TRIGGER settings_set_updated_at
    BEFORE UPDATE ON settings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE redirects (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    source_path    text        NOT NULL,
    target_url     text        NOT NULL,
    status_code    smallint    NOT NULL DEFAULT 301,
    is_active      boolean     NOT NULL DEFAULT true,
    hit_count      bigint      NOT NULL DEFAULT 0,
    last_hit_at    timestamptz,
    created_by     uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT redirects_source_key UNIQUE (source_path),
    CONSTRAINT redirects_source_check CHECK (
        source_path ~ '^/[^[:space:]]*$' AND source_path !~ '^//'
        AND char_length(source_path) <= 500
    ),
    -- Safe redirects only: http(s) or a site-relative path; no javascript:,
    -- no protocol-relative //host, no backslashes.
    CONSTRAINT redirects_target_check CHECK (
        target_url ~ '^(https?://|/)[^[:space:]\\]*$'
        AND target_url !~ '^//'
        AND char_length(target_url) <= 2000
    ),
    CONSTRAINT redirects_status_check CHECK (status_code IN (301, 302, 307, 308)),
    CONSTRAINT redirects_not_self CHECK (source_path <> target_url)
);

CREATE INDEX redirects_active_idx ON redirects (source_path) WHERE is_active;

CREATE TRIGGER redirects_set_updated_at
    BEFORE UPDATE ON redirects
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();