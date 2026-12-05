-- 000003_create_authentication (down)
-- WARNING: destroys all sessions, tokens and login history.

DROP TABLE IF EXISTS login_attempts;
DROP TABLE IF EXISTS email_verification_tokens;
DROP TABLE IF EXISTS password_reset_tokens;
DROP TABLE IF EXISTS sessions;