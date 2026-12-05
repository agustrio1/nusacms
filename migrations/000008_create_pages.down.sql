-- 000008_create_pages (down)
-- WARNING: destroys all pages and their revisions.

DROP TABLE IF EXISTS page_revisions;
DROP TABLE IF EXISTS pages;
DROP FUNCTION IF EXISTS prevent_page_cycle();