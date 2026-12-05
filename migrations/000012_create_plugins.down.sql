-- 000012_create_plugins (down)
-- WARNING: destroys plugin records, settings, hooks and activation history.
-- Plugin files on disk are NOT removed.

DROP TABLE IF EXISTS plugin_activations;
DROP TABLE IF EXISTS plugin_hooks;
DROP TABLE IF EXISTS plugin_settings;
DROP TABLE IF EXISTS plugins;