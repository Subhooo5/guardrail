-- Task 3: revocation and emergency stop.
--
-- Two independent kill switches: one per agent, one for the whole fleet. Both
-- are checked ahead of the permission model, so a halted agent's request is
-- never evaluated on its merits.

ALTER TABLE agents
    ADD COLUMN IF NOT EXISTS revoked_at     timestamptz,
    ADD COLUMN IF NOT EXISTS revoked_reason text;

-- A revoked agent is looked up on every single evaluate call, so the partial
-- index keeps that check cheap without indexing the (usual) NULL majority.
CREATE INDEX IF NOT EXISTS agents_revoked_idx ON agents (id) WHERE revoked_at IS NOT NULL;

-- Fleet-wide emergency stop.
--
-- CHECK (id) with a boolean primary key is what makes this a singleton: the
-- only value that satisfies it is true, and the primary key permits it once.
-- There is no way to insert a second row, so no code path has to decide which
-- row is authoritative.
CREATE TABLE IF NOT EXISTS system_state (
    id                    boolean PRIMARY KEY DEFAULT true CHECK (id),
    emergency_stop_active boolean NOT NULL DEFAULT false,
    activated_at          timestamptz,
    activated_reason      text
);

-- Seed the single row so the table is never empty and every read is an UPDATE
-- or a plain SELECT — never an upsert.
INSERT INTO system_state (id, emergency_stop_active)
VALUES (true, false)
ON CONFLICT (id) DO NOTHING;
