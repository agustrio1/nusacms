-- 000010_create_appearance (up)
-- Depends on: 000005 (categories), 000007 (posts), 000008 (pages)

CREATE TABLE menus (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name         text        NOT NULL,
    slug         citext      NOT NULL,
    description  text        NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT menus_slug_key UNIQUE (slug),
    CONSTRAINT menus_slug_check CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT menus_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 100)
);

CREATE TRIGGER menus_set_updated_at
    BEFORE UPDATE ON menus
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Theme-defined location (e.g. 'primary', 'footer') -> assigned menu.
CREATE TABLE menu_locations (
    location    text        PRIMARY KEY,
    menu_id     uuid        NOT NULL REFERENCES menus (id) ON DELETE CASCADE,
    updated_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT menu_locations_location_check CHECK (location ~ '^[a-z0-9]+(-[a-z0-9]+)*$')
);

CREATE INDEX menu_locations_menu_id_idx ON menu_locations (menu_id);

CREATE TABLE menu_items (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    menu_id        uuid        NOT NULL REFERENCES menus (id) ON DELETE CASCADE,
    parent_id      uuid        REFERENCES menu_items (id) ON DELETE CASCADE,
    item_type      text        NOT NULL,
    -- Exactly one target, matching item_type (see menu_items_target_check).
    page_id        uuid        REFERENCES pages (id) ON DELETE CASCADE,
    post_id        uuid        REFERENCES posts (id) ON DELETE CASCADE,
    category_id    uuid        REFERENCES categories (id) ON DELETE CASCADE,
    url            text,
    label          text        NOT NULL,
    title_attr     text        NOT NULL DEFAULT '',
    css_classes    text        NOT NULL DEFAULT '',
    opens_new_tab  boolean     NOT NULL DEFAULT false,
    sort_order     integer     NOT NULL DEFAULT 0,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT menu_items_type_check
        CHECK (item_type IN ('page', 'post', 'category', 'custom')),
    CONSTRAINT menu_items_label_check
        CHECK (char_length(btrim(label)) BETWEEN 1 AND 100),
    CONSTRAINT menu_items_target_check CHECK (
        (item_type = 'page'     AND page_id IS NOT NULL AND post_id IS NULL AND category_id IS NULL AND url IS NULL) OR
        (item_type = 'post'     AND post_id IS NOT NULL AND page_id IS NULL AND category_id IS NULL AND url IS NULL) OR
        (item_type = 'category' AND category_id IS NOT NULL AND page_id IS NULL AND post_id IS NULL AND url IS NULL) OR
        (item_type = 'custom'   AND url IS NOT NULL AND page_id IS NULL AND post_id IS NULL AND category_id IS NULL)
    ),
    -- Blocks javascript:, data: and protocol-relative URLs.
    CONSTRAINT menu_items_url_check CHECK (
        url IS NULL OR (url ~ '^(https?://|/|#|mailto:|tel:)' AND url !~ '^//')
    ),
    CONSTRAINT menu_items_parent_not_self CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE INDEX menu_items_menu_order_idx ON menu_items (menu_id, parent_id, sort_order);
CREATE INDEX menu_items_page_id_idx ON menu_items (page_id) WHERE page_id IS NOT NULL;
CREATE INDEX menu_items_post_id_idx ON menu_items (post_id) WHERE post_id IS NOT NULL;
CREATE INDEX menu_items_category_id_idx ON menu_items (category_id) WHERE category_id IS NOT NULL;

CREATE TRIGGER menu_items_set_updated_at
    BEFORE UPDATE ON menu_items
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Parent must be in the same menu and the hierarchy must not loop.
CREATE FUNCTION validate_menu_item_parent()
RETURNS trigger AS $$
DECLARE
    parent_menu uuid;
BEGIN
    IF NEW.parent_id IS NULL THEN
        RETURN NEW;
    END IF;

    SELECT menu_id INTO parent_menu FROM menu_items WHERE id = NEW.parent_id;
    IF parent_menu IS DISTINCT FROM NEW.menu_id THEN
        RAISE EXCEPTION 'menu item parent must belong to the same menu'
            USING ERRCODE = 'check_violation';
    END IF;

    IF EXISTS (
        WITH RECURSIVE ancestors (id, parent_id) AS (
            SELECT m.id, m.parent_id FROM menu_items m WHERE m.id = NEW.parent_id
            UNION
            SELECT m.id, m.parent_id
            FROM menu_items m JOIN ancestors a ON m.id = a.parent_id
        )
        SELECT 1 FROM ancestors WHERE id = NEW.id
    ) THEN
        RAISE EXCEPTION 'menu item hierarchy cycle detected'
            USING ERRCODE = 'check_violation';
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER menu_items_validate_parent
    BEFORE INSERT OR UPDATE OF parent_id, menu_id ON menu_items
    FOR EACH ROW EXECUTE FUNCTION validate_menu_item_parent();

CREATE TABLE widget_areas (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    slug         citext      NOT NULL,
    name         text        NOT NULL,
    description  text        NOT NULL DEFAULT '',
    -- false = declared by the theme, true = created by an administrator.
    is_custom    boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT widget_areas_slug_key UNIQUE (slug),
    CONSTRAINT widget_areas_slug_check CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    CONSTRAINT widget_areas_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 100)
);

CREATE TRIGGER widget_areas_set_updated_at
    BEFORE UPDATE ON widget_areas
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE widgets (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    area_id      uuid        NOT NULL REFERENCES widget_areas (id) ON DELETE CASCADE,
    -- e.g. recent-posts, categories, search, text, custom-html, social-links
    widget_type  text        NOT NULL,
    title        text        NOT NULL DEFAULT '',
    -- Validated per widget type; HTML inside is sanitized server-side.
    settings     jsonb       NOT NULL DEFAULT '{}'::jsonb,
    sort_order   integer     NOT NULL DEFAULT 0,
    is_active    boolean     NOT NULL DEFAULT true,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT widgets_type_check CHECK (widget_type ~ '^[a-z0-9][a-z0-9_.-]{0,59}$'),
    CONSTRAINT widgets_settings_check CHECK (jsonb_typeof(settings) = 'object')
);

CREATE INDEX widgets_area_order_idx ON widgets (area_id, sort_order) WHERE is_active;

CREATE TRIGGER widgets_set_updated_at
    BEFORE UPDATE ON widgets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();