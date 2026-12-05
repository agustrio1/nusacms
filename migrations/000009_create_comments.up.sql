-- 000009_create_comments (up)
-- Depends on: 000002 (users), 000007 (posts)

CREATE TABLE comments (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    post_id             uuid        NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    parent_id           uuid        REFERENCES comments (id) ON DELETE CASCADE,
    user_id             uuid        REFERENCES users (id) ON DELETE SET NULL,
    author_name         text        NOT NULL,
    author_email        citext      NOT NULL,
    author_url          text,
    author_ip           inet,
    author_user_agent   text        NOT NULL DEFAULT '',
    content             text        NOT NULL,
    status              text        NOT NULL DEFAULT 'pending',
    status_before_trash text,
    -- Maintained by trigger; the configured max depth is enforced by the service.
    depth               smallint    NOT NULL DEFAULT 0,
    moderated_by        uuid        REFERENCES users (id) ON DELETE SET NULL,
    moderated_at        timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    deleted_at          timestamptz,

    CONSTRAINT comments_author_name_check
        CHECK (char_length(btrim(author_name)) BETWEEN 1 AND 100),
    CONSTRAINT comments_author_url_check
        CHECK (author_url IS NULL OR author_url ~ '^https?://'),
    CONSTRAINT comments_content_check
        CHECK (char_length(btrim(content)) BETWEEN 1 AND 10000),
    CONSTRAINT comments_status_check
        CHECK (status IN ('pending', 'approved', 'spam', 'trashed')),
    CONSTRAINT comments_status_before_trash_check
        CHECK (status_before_trash IS NULL
               OR status_before_trash IN ('pending', 'approved', 'spam')),
    CONSTRAINT comments_trash_consistency
        CHECK ((status = 'trashed') = (deleted_at IS NOT NULL)),
    CONSTRAINT comments_depth_check CHECK (depth BETWEEN 0 AND 10),
    CONSTRAINT comments_parent_not_self CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE INDEX comments_post_approved_idx ON comments (post_id, created_at) WHERE status = 'approved';
CREATE INDEX comments_status_idx ON comments (status, created_at DESC);
CREATE INDEX comments_parent_id_idx ON comments (parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX comments_user_id_idx ON comments (user_id) WHERE user_id IS NOT NULL;
CREATE INDEX comments_author_email_idx ON comments (author_email);
CREATE INDEX comments_author_ip_idx ON comments (author_ip, created_at DESC);

CREATE TRIGGER comments_set_updated_at
    BEFORE UPDATE ON comments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A reply must belong to the same post as its parent; depth = parent depth + 1.
CREATE FUNCTION set_comment_depth()
RETURNS trigger AS $$
DECLARE
    parent_post  uuid;
    parent_depth smallint;
BEGIN
    IF NEW.parent_id IS NULL THEN
        NEW.depth := 0;
        RETURN NEW;
    END IF;

    SELECT post_id, depth INTO parent_post, parent_depth
    FROM comments WHERE id = NEW.parent_id;

    IF parent_post IS DISTINCT FROM NEW.post_id THEN
        RAISE EXCEPTION 'reply must belong to the same post as its parent'
            USING ERRCODE = 'check_violation';
    END IF;

    NEW.depth := parent_depth + 1;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER comments_set_depth
    BEFORE INSERT OR UPDATE OF parent_id, post_id ON comments
    FOR EACH ROW EXECUTE FUNCTION set_comment_depth();

-- Moderation history: one row per status change.
CREATE TABLE comment_moderation_log (
    id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    comment_id    uuid        NOT NULL REFERENCES comments (id) ON DELETE CASCADE,
    moderator_id  uuid        REFERENCES users (id) ON DELETE SET NULL,
    from_status   text,
    to_status     text        NOT NULL,
    reason        text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT comment_moderation_log_to_status_check
        CHECK (to_status IN ('pending', 'approved', 'spam', 'trashed'))
);

CREATE INDEX comment_moderation_log_comment_idx
    ON comment_moderation_log (comment_id, created_at DESC);