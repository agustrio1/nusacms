-- 000008_create_pages (up)
-- Depends on: 000002 (users), 000006 (media)

CREATE TABLE pages (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- SET NULL: deleting a parent moves its children to the top level.
    parent_id           uuid        REFERENCES pages (id) ON DELETE SET NULL,
    author_id           uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    title               text        NOT NULL,
    slug                citext      NOT NULL,
    template            text        NOT NULL DEFAULT 'default',
    menu_order          integer     NOT NULL DEFAULT 0,
    content             jsonb       NOT NULL DEFAULT '[]'::jsonb,
    content_html        text        NOT NULL DEFAULT '',
    status              text        NOT NULL DEFAULT 'draft',
    status_before_trash text,
    featured_media_id   uuid        REFERENCES media (id) ON DELETE SET NULL,
    seo_title           text,
    seo_description     text,
    canonical_url       text,
    meta                jsonb       NOT NULL DEFAULT '{}'::jsonb,
    published_at        timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    deleted_at          timestamptz,
    search_vector       tsvector GENERATED ALWAYS AS (
        to_tsvector('simple', title)
    ) STORED,

    CONSTRAINT pages_slug_key UNIQUE (slug),
    CONSTRAINT pages_slug_check CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT pages_title_check CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    CONSTRAINT pages_template_check CHECK (template ~ '^[a-z0-9_-]{1,60}$'),
    CONSTRAINT pages_status_check CHECK (status IN ('draft', 'published', 'trashed')),
    CONSTRAINT pages_status_before_trash_check CHECK (
        status_before_trash IS NULL OR status_before_trash IN ('draft', 'published')
    ),
    CONSTRAINT pages_trash_consistency CHECK ((status = 'trashed') = (deleted_at IS NOT NULL)),
    CONSTRAINT pages_publish_date_check CHECK (status <> 'published' OR published_at IS NOT NULL),
    CONSTRAINT pages_parent_not_self CHECK (parent_id IS NULL OR parent_id <> id),
    CONSTRAINT pages_content_check CHECK (jsonb_typeof(content) = 'array'),
    CONSTRAINT pages_meta_check CHECK (jsonb_typeof(meta) = 'object')
);

CREATE INDEX pages_parent_order_idx ON pages (parent_id, menu_order);
CREATE INDEX pages_author_id_idx ON pages (author_id);
CREATE INDEX pages_featured_media_id_idx ON pages (featured_media_id) WHERE featured_media_id IS NOT NULL;
CREATE INDEX pages_status_idx ON pages (status, created_at DESC);
CREATE INDEX pages_search_idx ON pages USING gin (search_vector);
CREATE INDEX pages_title_trgm_idx ON pages USING gin (title gin_trgm_ops);

CREATE TRIGGER pages_set_updated_at
    BEFORE UPDATE ON pages
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Reject parent chains that loop back to the row itself.
CREATE FUNCTION prevent_page_cycle()
RETURNS trigger AS $$
BEGIN
    IF NEW.parent_id IS NULL THEN
        RETURN NEW;
    END IF;

    IF EXISTS (
        WITH RECURSIVE ancestors (id, parent_id) AS (
            SELECT p.id, p.parent_id FROM pages p WHERE p.id = NEW.parent_id
            UNION
            SELECT p.id, p.parent_id
            FROM pages p JOIN ancestors a ON p.id = a.parent_id
        )
        SELECT 1 FROM ancestors WHERE id = NEW.id
    ) THEN
        RAISE EXCEPTION 'page hierarchy cycle detected'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER pages_prevent_cycle
    BEFORE INSERT OR UPDATE OF parent_id ON pages
    FOR EACH ROW EXECUTE FUNCTION prevent_page_cycle();

CREATE TABLE page_revisions (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    page_id          uuid        NOT NULL REFERENCES pages (id) ON DELETE CASCADE,
    revision_number  integer     NOT NULL,
    author_id        uuid        REFERENCES users (id) ON DELETE SET NULL,
    title            text        NOT NULL,
    content          jsonb       NOT NULL DEFAULT '[]'::jsonb,
    meta             jsonb       NOT NULL DEFAULT '{}'::jsonb,
    is_autosave      boolean     NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT page_revisions_number_key UNIQUE (page_id, revision_number),
    CONSTRAINT page_revisions_number_check CHECK (revision_number > 0),
    CONSTRAINT page_revisions_content_check CHECK (jsonb_typeof(content) = 'array')
);

CREATE INDEX page_revisions_page_created_idx ON page_revisions (page_id, created_at DESC);
CREATE INDEX page_revisions_author_id_idx ON page_revisions (author_id) WHERE author_id IS NOT NULL;