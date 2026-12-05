-- 000001_initial_extensions (up)
-- Depends on: nothing.

-- gen_random_uuid() is built in on PostgreSQL 13+; pgcrypto is kept for
-- cryptographic helpers that later phases may need.
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- Case-insensitive text for emails and slugs.
CREATE EXTENSION IF NOT EXISTS citext;

-- Trigram indexes for fast ILIKE / search.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Shared trigger function to maintain updated_at columns.
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;