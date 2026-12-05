-- 000005_create_taxonomy (down)
-- WARNING: destroys all categories and tags. Roll back 000007 first.

DROP TABLE IF EXISTS tags;
DROP TABLE IF EXISTS categories;
DROP FUNCTION IF EXISTS prevent_category_cycle();