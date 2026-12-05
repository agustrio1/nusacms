-- 000006_create_media (down)
-- WARNING: destroys media records. Files in storage are NOT removed.
-- Roll back 000007 and 000008 first (they reference media).

DROP TABLE IF EXISTS media;
DROP TABLE IF EXISTS media_folders;