-- 000007_create_posts (up)
-- Depends on: 000002 (users), 000005 (categories, tags), 000006 (media)

CREATE TABLE posts (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- RESTRICT: reassign or delete content before deleting its author.
    author_id           uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    title               text        NOT NULL,
    slug                citext      NOT NULL,
    excerpt             text        NOT NULL DEFAULT '',
    -- Structured blocks (validated and sanitized server-side).
    content             jsonb       NOT NULL DEFAULT '[]'::jsonb,
    -- Server-generated, sanitized render of content. Never client-supplied.
    content_html        text        NOT NULL DEFAULT '',
    status              text        NOT NULL DEFAULT 'draft',
    status_before_trash text,
    is_featured         boolean     NOT NULL DEFAULT false,
    is_sticky           boolean     NOT NULL DEFAULT false,
    allow_comments      boolean     NOT NULL DEFAULT true,
    featured_media_id   uuid        REFERENCES media (id) ON DELETE SET NULL,
    seo_title           text,
    seo_description     text,
    canonical_url       text,
    meta                jsonb       NOT NULL DEFAULT '{}'::jsonb,
    -- Publish date; for 'scheduled' posts this is the future publish time.
    published_at        timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    deleted_at          timestamptz,
    search_vector       tsvector GENERATED ALWAYS AS (
        to_tsvector('simple', title || ' ' || excerpt)
    ) STORED,

    CONSTRAINT posts_slug_key UNIQUE (slug),
    CONSTRAINT posts_slug_check CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT posts_title_check CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT posts_status_check CHECK (
        status IN ('draft', 'pending', 'scheduled', 'published', 'archived', 'trashed')
    ),
    CONSTRAINT posts_status_before_trash_check CHECK (
        status_before_trash IS NULL OR
        status_before_trash IN ('draft', 'pending', 'scheduled', 'published', 'archived')
    ),
    -- trashed <=> deleted_at is set
    CONSTRAINT posts_trash_consistency CHECK ((status = 'trashed') = (deleted_at IS NOT NULL)),
    CONSTRAINT posts_publish_date_check CHECK (
        status NOT IN ('scheduled', 'published') OR published_at IS NOT NULL
    ),
    CONSTRAINT posts_content_check CHECK (jsonb_typeof(content) = 'array'),
    CONSTRAINT posts_meta_check CHECK (jsonb_typeof(meta) = 'object')
);

CREATE INDEX posts_author_id_idx ON posts (author_id);
CREATE INDEX posts_featured_media_id_idx ON posts (featured_media_id) WHERE featured_media_id IS NOT NULL;
CREATE INDEX posts_status_idx ON posts (status, created_at DESC);
-- Public listing
CREATE INDEX posts_published_idx ON posts (published_at DESC) WHERE status = 'published';
CREATE INDEX posts_sticky_idx ON posts (published_at DESC) WHERE status = 'published' AND is_sticky;
-- Scheduler: find due posts quickly
CREATE INDEX posts_scheduled_idx ON posts (published_at) WHERE status = 'scheduled';
-- Search
CREATE INDEX posts_search_idx ON posts USING gin (search_vector);
CREATE INDEX posts_title_trgm_idx ON posts USING gin (title gin_trgm_ops);

CREATE TRIGGER posts_set_updated_at
    BEFORE UPDATE ON posts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE post_categories (
    post_id      uuid        NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    category_id  uuid        NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    is_primary   boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, category_id)
);

CREATE INDEX post_categories_category_id_idx ON post_categories (category_id);
-- At most one primary category per post.
CREATE UNIQUE INDEX post_categories_one_primary_idx ON post_categories (post_id) WHERE is_primary;

CREATE TABLE post_tags (
    post_id     uuid        NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    tag_id      uuid        NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (post_id, tag_id)
);

CREATE INDEX post_tags_tag_id_idx ON post_tags (tag_id);

CREATE TABLE post_revisions (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    post_id          uuid        NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    revision_number  integer     NOT NULL,
    author_id        uuid        REFERENCES users (id) ON DELETE SET NULL,
    title            text        NOT NULL,
    excerpt          text        NOT NULL DEFAULT '',
    content          jsonb       NOT NULL DEFAULT '[]'::jsonb,
    -- Snapshot of SEO and other metadata at this revision.
    meta             jsonb       NOT NULL DEFAULT '{}'::jsonb,
    is_autosave      boolean     NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT post_revisions_number_key UNIQUE (post_id, revision_number),
    CONSTRAINT post_revisions_number_check CHECK (revision_number > 0),
    CONSTRAINT post_revisions_content_check CHECK (jsonb_typeof(content) = 'array')
);

CREATE INDEX post_revisions_post_created_idx ON post_revisions (post_id, created_at DESC);
CREATE INDEX post_revisions_author_id_idx ON post_revisions (author_id) WHERE author_id IS NOT NULL;