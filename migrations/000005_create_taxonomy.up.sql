-- 000005_create_taxonomy (up)
-- Depends on: 000001 (citext, set_updated_at)

CREATE TABLE categories (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id        uuid        REFERENCES categories (id) ON DELETE SET NULL,
    name             text        NOT NULL,
    slug             citext      NOT NULL,
    description      text        NOT NULL DEFAULT '',
    seo_title        text,
    seo_description  text,
    canonical_url    text,
    sort_order       integer     NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT categories_slug_key UNIQUE (slug),
    CONSTRAINT categories_slug_check CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT categories_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
    CONSTRAINT categories_parent_not_self CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE INDEX categories_parent_id_idx ON categories (parent_id);

CREATE TRIGGER categories_set_updated_at
    BEFORE UPDATE ON categories
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Reject parent chains that loop back to the row itself.
CREATE FUNCTION prevent_category_cycle()
RETURNS trigger AS $$
BEGIN
    IF NEW.parent_id IS NULL THEN
        RETURN NEW;
    END IF;

    IF EXISTS (
        WITH RECURSIVE ancestors (id, parent_id) AS (
            SELECT c.id, c.parent_id FROM categories c WHERE c.id = NEW.parent_id
            UNION
            SELECT c.id, c.parent_id
            FROM categories c JOIN ancestors a ON c.id = a.parent_id
        )
        SELECT 1 FROM ancestors WHERE id = NEW.id
    ) THEN
        RAISE EXCEPTION 'category hierarchy cycle detected'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER categories_prevent_cycle
    BEFORE INSERT OR UPDATE OF parent_id ON categories
    FOR EACH ROW EXECUTE FUNCTION prevent_category_cycle();

CREATE TABLE tags (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name             citext      NOT NULL,
    slug             citext      NOT NULL,
    description      text        NOT NULL DEFAULT '',
    seo_title        text,
    seo_description  text,
    canonical_url    text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT tags_name_key UNIQUE (name),
    CONSTRAINT tags_slug_key UNIQUE (slug),
    CONSTRAINT tags_slug_check CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT tags_name_check CHECK (char_length(btrim(name::text)) BETWEEN 1 AND 60)
);

CREATE TRIGGER tags_set_updated_at
    BEFORE UPDATE ON tags
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();