-- 000004_create_rbac (up)
-- Depends on: 000002 (users)

CREATE TABLE roles (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    slug         citext      NOT NULL,
    name         text        NOT NULL,
    description  text        NOT NULL DEFAULT '',
    -- System roles (the six defaults) cannot be deleted or re-slugged.
    is_system    boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT roles_slug_key UNIQUE (slug),
    CONSTRAINT roles_slug_check CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT roles_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 60)
);

CREATE TRIGGER roles_set_updated_at
    BEFORE UPDATE ON roles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE permissions (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Dotted key such as posts.edit_own
    key          text        NOT NULL,
    description  text        NOT NULL DEFAULT '',
    group_name   text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT permissions_key_key UNIQUE (key),
    CONSTRAINT permissions_key_check CHECK (key ~ '^[a-z0-9_]+\.[a-z0-9_]+$')
);

CREATE INDEX permissions_group_name_idx ON permissions (group_name);

CREATE TABLE role_permissions (
    role_id        uuid        NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
    permission_id  uuid        NOT NULL REFERENCES permissions (id) ON DELETE CASCADE,
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, permission_id)
);

CREATE INDEX role_permissions_permission_id_idx ON role_permissions (permission_id);

CREATE TABLE user_roles (
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- RESTRICT: a role that still has members cannot be deleted.
    role_id      uuid        NOT NULL REFERENCES roles (id) ON DELETE RESTRICT,
    assigned_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    assigned_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role_id)
);

CREATE INDEX user_roles_role_id_idx ON user_roles (role_id);

-- Defense in depth: system roles are immutable in identity.
CREATE FUNCTION prevent_system_role_changes()
RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.is_system THEN
            RAISE EXCEPTION 'system role % cannot be deleted', OLD.slug
                USING ERRCODE = 'restrict_violation';
        END IF;
        RETURN OLD;
    END IF;

    IF OLD.is_system AND (NEW.slug IS DISTINCT FROM OLD.slug
                          OR NEW.is_system IS DISTINCT FROM OLD.is_system) THEN
        RAISE EXCEPTION 'system role % cannot be renamed or demoted', OLD.slug
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER roles_protect_system
    BEFORE UPDATE OR DELETE ON roles
    FOR EACH ROW EXECUTE FUNCTION prevent_system_role_changes();

-- Explicit Super Admin protection: the last Super Admin cannot be removed.
-- Note: two concurrent transactions removing two different Super Admins could
-- both pass this check. The service layer must run such changes in one
-- transaction with a lock (implemented in Phase 4).
CREATE FUNCTION prevent_last_super_admin_removal()
RETURNS trigger AS $$
DECLARE
    sa_id uuid;
BEGIN
    SELECT id INTO sa_id FROM roles WHERE slug = 'super-admin';

    IF sa_id IS NOT NULL AND OLD.role_id = sa_id THEN
        IF NOT EXISTS (
            SELECT 1 FROM user_roles
            WHERE role_id = sa_id AND user_id <> OLD.user_id
        ) THEN
            RAISE EXCEPTION 'cannot remove the last super admin'
                USING ERRCODE = 'restrict_violation';
        END IF;
    END IF;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER user_roles_protect_last_super_admin
    BEFORE DELETE ON user_roles
    FOR EACH ROW EXECUTE FUNCTION prevent_last_super_admin_removal();