-- Store agent API keys as hashes rather than plaintext.
--
-- Storage format only: keys are still generated the same way and still returned
-- to the caller once at creation. What changes is that a leak of the agents
-- table no longer hands over working credentials.
--
-- sha256 with no salt or stretching is deliberate: an API key is 32 bytes of
-- CSPRNG output, not a human-chosen password, so it is not brute-forceable and
-- the lookup has to stay a single indexed probe on the hot auth path.

ALTER TABLE agents ADD COLUMN IF NOT EXISTS api_key_hash text;

-- Backfill from the plaintext column, then drop it. Guarded so re-running this
-- migration against an already-migrated database is a no-op rather than an error.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
         WHERE table_schema = 'public' AND table_name = 'agents' AND column_name = 'api_key'
    ) THEN
        UPDATE agents
           SET api_key_hash = encode(sha256(api_key::bytea), 'hex')
         WHERE api_key_hash IS NULL;

        -- Dropping the column also drops its UNIQUE constraint.
        ALTER TABLE agents DROP COLUMN api_key;
    END IF;
END
$$;

ALTER TABLE agents ALTER COLUMN api_key_hash SET NOT NULL;

-- A unique index rather than a named constraint, so re-running is idempotent.
CREATE UNIQUE INDEX IF NOT EXISTS agents_api_key_hash_key ON agents (api_key_hash);
