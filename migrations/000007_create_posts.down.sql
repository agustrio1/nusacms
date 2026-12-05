-- 000007_create_posts (down)
-- WARNING: destroys all posts, revisions and their category/tag links.

DROP TABLE IF EXISTS post_revisions;
DROP TABLE IF EXISTS post_tags;
DROP TABLE IF EXISTS post_categories;
DROP TABLE IF EXISTS posts;