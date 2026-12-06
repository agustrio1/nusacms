-- name: ListCategories :many
SELECT c.*,
       (SELECT count(*)
        FROM post_categories pc
        JOIN posts p ON p.id = pc.post_id
        WHERE pc.category_id = c.id AND p.deleted_at IS NULL) AS post_count
FROM categories c
ORDER BY c.sort_order, c.name;

-- name: GetCategoryByID :one
SELECT * FROM categories WHERE id = sqlc.arg(id);

-- name: CategorySlugExists :one
SELECT EXISTS (
    SELECT 1 FROM categories
    WHERE slug = sqlc.arg(slug)
      AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
) AS taken;

-- name: CreateCategory :one
INSERT INTO categories (
    parent_id, name, slug, description,
    seo_title, seo_description, canonical_url, sort_order
) VALUES (
    sqlc.narg(parent_id), sqlc.arg(name), sqlc.arg(slug), sqlc.arg(description),
    sqlc.narg(seo_title), sqlc.narg(seo_description), sqlc.narg(canonical_url), sqlc.arg(sort_order)
)
RETURNING *;

-- name: UpdateCategory :one
UPDATE categories
SET parent_id       = sqlc.narg(parent_id),
    name            = sqlc.arg(name),
    slug            = sqlc.arg(slug),
    description     = sqlc.arg(description),
    seo_title       = sqlc.narg(seo_title),
    seo_description = sqlc.narg(seo_description),
    canonical_url   = sqlc.narg(canonical_url),
    sort_order      = sqlc.arg(sort_order)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteCategory :exec
DELETE FROM categories WHERE id = sqlc.arg(id);

-- name: ListTags :many
-- The service must escape % and _ in the search term before passing it in.
SELECT t.*,
       (SELECT count(*)
        FROM post_tags pt
        JOIN posts p ON p.id = pt.post_id
        WHERE pt.tag_id = t.id AND p.deleted_at IS NULL) AS post_count
FROM tags t
WHERE sqlc.narg(search)::text IS NULL
   OR t.name::text ILIKE '%' || sqlc.narg(search)::text || '%'
ORDER BY t.name
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountTags :one
SELECT count(*) FROM tags t
WHERE sqlc.narg(search)::text IS NULL
   OR t.name::text ILIKE '%' || sqlc.narg(search)::text || '%';

-- name: GetTagByID :one
SELECT * FROM tags WHERE id = sqlc.arg(id);

-- name: ListTagsByNames :many
-- Names must be lower-cased by the caller (tags.name is citext).
SELECT * FROM tags WHERE lower(name::text) = ANY(sqlc.arg(names)::text[]);

-- name: TagSlugExists :one
SELECT EXISTS (
    SELECT 1 FROM tags
    WHERE slug = sqlc.arg(slug)
      AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
) AS taken;

-- name: CreateTag :one
INSERT INTO tags (name, slug, description, seo_title, seo_description, canonical_url)
VALUES (
    sqlc.arg(name), sqlc.arg(slug), sqlc.arg(description),
    sqlc.narg(seo_title), sqlc.narg(seo_description), sqlc.narg(canonical_url)
)
RETURNING *;

-- name: UpdateTag :one
UPDATE tags
SET name            = sqlc.arg(name),
    slug            = sqlc.arg(slug),
    description     = sqlc.arg(description),
    seo_title       = sqlc.narg(seo_title),
    seo_description = sqlc.narg(seo_description),
    canonical_url   = sqlc.narg(canonical_url)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteTag :exec
DELETE FROM tags WHERE id = sqlc.arg(id);