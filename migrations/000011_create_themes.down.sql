-- 000011_create_themes (down)
-- WARNING: destroys theme records, theme settings and activation history.
-- Theme files on disk are NOT removed.

DROP TABLE IF EXISTS theme_activations;
DROP TABLE IF EXISTS theme_settings;
DROP TABLE IF EXISTS themes;