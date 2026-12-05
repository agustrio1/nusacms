-- 000014_create_audit (down)
-- WARNING: permanently destroys the entire audit trail. Never run in production.

DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS audit_logs;
DROP FUNCTION IF EXISTS audit_logs_block_mutation();