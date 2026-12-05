-- 000003_create_authentication (up)
-- Depends on: 000002 (users)
-- Only SHA-256 hashes (32 bytes) of tokens are stored, never raw tokens.

CREATE TABLE sessions (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash    bytea       NOT NULL,
    csrf_secret   bytea       NOT NULL,
    ip_address    inet,
    user_agent    text        NOT NULL DEFAULT '',
    remember_me   boolean     NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    rotated_at    timestamptz,
    expires_at    timestamptz NOT NULL,
    revoked_at    timestamptz,

    CONSTRAINT sessions_token_hash_len CHECK (octet_length(token_hash) = 32),
    CONSTRAINT sessions_expiry_check CHECK (expires_at > created_at)
);

CREATE UNIQUE INDEX sessions_token_hash_key ON sessions (token_hash);
CREATE INDEX sessions_user_id_idx ON sessions (user_id) WHERE revoked_at IS NULL;
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

CREATE TABLE password_reset_tokens (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash    bytea       NOT NULL,
    requested_ip  inet,
    expires_at    timestamptz NOT NULL,
    used_at       timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT password_reset_tokens_hash_len CHECK (octet_length(token_hash) = 32),
    CONSTRAINT password_reset_tokens_expiry_check CHECK (expires_at > created_at)
);

CREATE UNIQUE INDEX password_reset_tokens_hash_key ON password_reset_tokens (token_hash);
CREATE INDEX password_reset_tokens_user_id_idx ON password_reset_tokens (user_id);
CREATE INDEX password_reset_tokens_expires_at_idx ON password_reset_tokens (expires_at);

CREATE TABLE email_verification_tokens (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The address being verified (may differ from users.email during a change).
    email       citext      NOT NULL,
    token_hash  bytea       NOT NULL,
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT email_verification_tokens_hash_len CHECK (octet_length(token_hash) = 32),
    CONSTRAINT email_verification_tokens_expiry_check CHECK (expires_at > created_at)
);

CREATE UNIQUE INDEX email_verification_tokens_hash_key ON email_verification_tokens (token_hash);
CREATE INDEX email_verification_tokens_user_id_idx ON email_verification_tokens (user_id);
CREATE INDEX email_verification_tokens_expires_at_idx ON email_verification_tokens (expires_at);

-- Record of every login attempt (success or failure), used for lockout and
-- rate limiting. The user_id is kept as NULL-able so history survives deletion.
CREATE TABLE login_attempts (
    id              bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    identifier      citext      NOT NULL,
    user_id         uuid        REFERENCES users (id) ON DELETE SET NULL,
    ip_address      inet        NOT NULL,
    user_agent      text        NOT NULL DEFAULT '',
    success         boolean     NOT NULL,
    failure_reason  text,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX login_attempts_identifier_idx ON login_attempts (identifier, created_at DESC);
CREATE INDEX login_attempts_ip_idx ON login_attempts (ip_address, created_at DESC);
CREATE INDEX login_attempts_user_id_idx ON login_attempts (user_id) WHERE user_id IS NOT NULL;