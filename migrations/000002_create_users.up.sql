-- 000002_create_users (up)
-- Depends on: 000001 (citext, set_updated_at)

CREATE TABLE users (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email               citext      NOT NULL,
    username            citext      NOT NULL,
    display_name        text        NOT NULL,
    password_hash       text        NOT NULL,
    status              text        NOT NULL DEFAULT 'active',
    email_verified_at   timestamptz,
    bio                 text        NOT NULL DEFAULT '',
    avatar_url          text,
    locale              text        NOT NULL DEFAULT 'id',
    timezone            text        NOT NULL DEFAULT 'Asia/Jakarta',
    -- Secret is encrypted by the application before storage.
    two_factor_enabled  boolean     NOT NULL DEFAULT false,
    two_factor_secret   bytea,
    failed_login_count  integer     NOT NULL DEFAULT 0,
    locked_until        timestamptz,
    last_login_at       timestamptz,
    last_login_ip       inet,
    password_changed_at timestamptz NOT NULL DEFAULT now(),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    deleted_at          timestamptz,

    CONSTRAINT users_status_check
        CHECK (status IN ('active', 'pending', 'suspended')),
    CONSTRAINT users_email_check
        CHECK (position('@' IN email::text) > 1),
    CONSTRAINT users_username_check
        CHECK (username ~ '^[a-z0-9_.-]{3,40}$'),
    CONSTRAINT users_display_name_check
        CHECK (char_length(btrim(display_name)) BETWEEN 1 AND 100),
    CONSTRAINT users_failed_login_count_check
        CHECK (failed_login_count >= 0)
);

-- Partial unique indexes: a soft-deleted user frees its email/username.
CREATE UNIQUE INDEX users_email_key ON users (email) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX users_username_key ON users (username) WHERE deleted_at IS NULL;
CREATE INDEX users_status_idx ON users (status) WHERE deleted_at IS NULL;
CREATE INDEX users_created_at_idx ON users (created_at DESC);

CREATE TRIGGER users_set_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();