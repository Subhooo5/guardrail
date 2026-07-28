-- Task 5: benchmark harness.
--
-- One row per run. A run measures two things against the real enforcement
-- components: whether Guardrail decided what the policy says it should
-- (accuracy), and how long each decision took (latency).
--
-- Runs are self-tests, so they never appear in audit_log — that table is the
-- record of real agent activity, and salting it with synthetic traffic would
-- make it useless for the thing it exists for.

CREATE TABLE IF NOT EXISTS benchmark_runs (
    id            uuid PRIMARY KEY     DEFAULT gen_random_uuid(),
    started_at    timestamptz NOT NULL DEFAULT now(),
    completed_at  timestamptz,

    agent_count   integer NOT NULL DEFAULT 0,
    actions_run   integer NOT NULL DEFAULT 0,

    -- correct_decisions counts actions where Guardrail's answer matched the
    -- harness's independently computed prediction.
    correct_decisions integer      NOT NULL DEFAULT 0,
    accuracy_pct      numeric(5,2) NOT NULL DEFAULT 0,

    latency_p50_ms double precision NOT NULL DEFAULT 0,
    latency_p95_ms double precision NOT NULL DEFAULT 0,
    latency_p99_ms double precision NOT NULL DEFAULT 0,

    -- [{agent_id, agent_name, actions, accuracy_pct}] — enough for the
    -- dashboard's per-agent view without a second table to join.
    per_agent_breakdown jsonb NOT NULL DEFAULT '[]'::jsonb
);

CREATE INDEX IF NOT EXISTS benchmark_runs_started_idx ON benchmark_runs (started_at DESC);
