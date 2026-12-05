-- 000014_create_audit (up)
-- Depends on: 000001 (set_updated_at not needed), 000002 (notifications -> users)

-- Append-only audit trail.
-- actor_id deliberately has NO foreign key: a FK with ON DELETE SET NULL would
-- UPDATE audit rows when a user is deleted and be blocked by the immutability
-- trigger. actor_label keeps a readable snapshot (username or email).
-- Services must strip secrets (passwords, tokens, API secrets) from
-- before_data / after_data before writing.
CREATE TABLE audit_logs (
    id           bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id     uuid,
    actor_label  text        NOT NULL DEFAULT '',
    action       text        NOT NULL,
    entity_type  text        NOT NULL,
    entity_id    text,
    before_data  jsonb,
    after_data   jsonb,
    ip_address   inet,
    user_agent   text        NOT NULL DEFAULT '',
    request_id   text        NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),

    -- e.g. user.login, post.publish, plugin.activate
    CONSTRAINT audit_logs_action_check CHECK (action ~ '^[a-z0-9_]+(\.[a-z0-9_]+)+$'),
    CONSTRAINT audit_logs_entity_type_check CHECK (entity_type ~ '^[a-z0-9_]+$')
);

CREATE INDEX audit_logs_created_at_idx ON audit_logs (created_at DESC);
CREATE INDEX audit_logs_actor_idx ON audit_logs (actor_id, created_at DESC) WHERE actor_id IS NOT NULL;
CREATE INDEX audit_logs_entity_idx ON audit_logs (entity_type, entity_id);
CREATE INDEX audit_logs_action_idx ON audit_logs (action, created_at DESC);
CREATE INDEX audit_logs_request_id_idx ON audit_logs (request_id) WHERE request_id <> '';

CREATE FUNCTION audit_logs_block_mutation()
RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only'
        USING ERRCODE = 'restrict_violation';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER audit_logs_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_block_mutation();

CREATE TRIGGER audit_logs_no_truncate
    BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_block_mutation();

CREATE TABLE notifications (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type        text        NOT NULL,
    title       text        NOT NULL,
    body        text        NOT NULL DEFAULT '',
    data        jsonb       NOT NULL DEFAULT '{}'::jsonb,
    url         text,
    read_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT notifications_type_check CHECK (type ~ '^[a-z0-9_.-]{1,60}$'),
    CONSTRAINT notifications_title_check CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT notifications_data_check CHECK (jsonb_typeof(data) = 'object'),
    CONSTRAINT notifications_url_check CHECK (
        url IS NULL OR (url ~ '^(https?://|/)' AND url !~ '^//')
    )
);

CREATE INDEX notifications_user_created_idx ON notifications (user_id, created_at DESC);
CREATE INDEX notifications_user_unread_idx ON notifications (user_id, created_at DESC) WHERE read_at IS NULL;