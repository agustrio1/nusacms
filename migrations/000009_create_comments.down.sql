-- 000009_create_comments (down)
-- WARNING: destroys all comments and moderation history.

DROP TABLE IF EXISTS comment_moderation_log;
DROP TABLE IF EXISTS comments;
DROP FUNCTION IF EXISTS set_comment_depth();