-- 000015_create_api (up)
-- Depends on: 000002 (users)

CREATE TABLE api_tokens (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name          text        NOT NULL,
    -- SHA-256 of the token. The raw token is shown once and never stored.
    token_hash    bytea       NOT NULL,
    -- First 8 characters, for identifying a token in the UI.
    token_prefix  text        NOT NULL,
    scopes        text[]      NOT NULL DEFAULT '{}',
    last_used_at  timestamptz,
    last_used_ip  inet,
    expires_at    timestamptz,
    revoked_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT api_tokens_hash_len CHECK (octet_length(token_hash) = 32),
    CONSTRAINT api_tokens_prefix_check CHECK (char_length(token_prefix) = 8),
    CONSTRAINT api_tokens_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
    CONSTRAINT api_tokens_expiry_check CHECK (expires_at IS NULL OR expires_at > created_at)
);

CREATE UNIQUE INDEX api_tokens_hash_key ON api_tokens (token_hash);
CREATE INDEX api_tokens_user_id_idx ON api_tokens (user_id) WHERE revoked_at IS NULL;

CREATE TABLE webhooks (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name              text        NOT NULL,
    url               text        NOT NULL,
    -- HMAC signing secret, encrypted by the application. It must be readable
    -- to sign deliveries, so a one-way hash is not an option here.
    secret_encrypted  bytea       NOT NULL,
    events            text[]      NOT NULL,
    is_active         boolean     NOT NULL DEFAULT true,
    failure_count     integer     NOT NULL DEFAULT 0,
    last_delivery_at  timestamptz,
    last_status_code  integer,
    created_by        uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT webhooks_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
    CONSTRAINT webhooks_url_check CHECK (url ~ '^https?://[^[:space:]]+$'),
    CONSTRAINT webhooks_events_check CHECK (cardinality(events) > 0),
    CONSTRAINT webhooks_failure_count_check CHECK (failure_count >= 0)
);

CREATE INDEX webhooks_active_idx ON webhooks (is_active);
CREATE INDEX webhooks_created_by_idx ON webhooks (created_by) WHERE created_by IS NOT NULL;

CREATE TRIGGER webhooks_set_updated_at
    BEFORE UPDATE ON webhooks
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();