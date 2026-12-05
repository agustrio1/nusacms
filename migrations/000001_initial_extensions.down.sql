-- 000001_initial_extensions (down)
-- WARNING: no CASCADE on purpose. If later migrations still use citext,
-- pg_trgm or set_updated_at(), these statements fail. Roll those
-- migrations back first.

DROP FUNCTION IF EXISTS set_updated_at();
DROP EXTENSION IF EXISTS pg_trgm;
DROP EXTENSION IF EXISTS citext;
DROP EXTENSION IF EXISTS pgcrypto;