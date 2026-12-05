-- 000015_create_api (down)
-- WARNING: destroys all API tokens and webhooks.

DROP TABLE IF EXISTS webhooks;
DROP TABLE IF EXISTS api_tokens;