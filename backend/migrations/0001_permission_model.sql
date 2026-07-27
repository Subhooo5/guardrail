-- Task 1: permission model.
--
-- Three tables carry the evaluate -> decide -> log pipeline: who the agent is,
-- what it is scoped to do, and an append-only record of every decision made.

CREATE TABLE IF NOT EXISTS agents (
    id         uuid PRIMARY KEY     DEFAULT gen_random_uuid(),
    name       text        NOT NULL,
    -- Identifies the caller on POST /v1/actions/evaluate, so agent_id never has
    -- to be taken on trust from the request body.
    api_key    text        NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_policies (
    agent_id           uuid PRIMARY KEY REFERENCES agents (id) ON DELETE CASCADE,
    allowed_actions    text[]      NOT NULL DEFAULT '{}',
    allowed_categories text[]      NOT NULL DEFAULT '{}',
    updated_at         timestamptz NOT NULL DEFAULT now()
);

-- One global, append-only hash chain. Each row commits to its predecessor, so
-- editing or removing any historical decision invalidates every hash after it.
CREATE TABLE IF NOT EXISTS audit_log (
    id         uuid PRIMARY KEY     DEFAULT gen_random_uuid(),
    agent_id   uuid REFERENCES agents (id),
    action     text,
    category   text,
    decision   text        NOT NULL CHECK (decision IN ('allow', 'deny')),
    reason     text,
    prev_hash  text,
    hash       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- The chain is read newest-first, and verified by walking it oldest-first.
-- (created_at, id) is the chain's total order; appends are serialised by an
-- advisory lock so this ordering matches insertion order exactly.
CREATE INDEX IF NOT EXISTS audit_log_chain_idx ON audit_log (created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS audit_log_agent_idx ON audit_log (agent_id, created_at DESC);
