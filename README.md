# Guardrail

**Real-time governance infrastructure for autonomous financial agents.**

Guardrail sits between your agents and the actions they take. It evaluates every request against an
explicit policy, enforces spend caps in real time, and gives a human operator one place to watch the
fleet, revoke authority instantly, and audit exactly what was allowed and why.

Built for Codestreet 2026.

---

## What it does

| Capability                      | Where it lives                 |
| ------------------------------- | ------------------------------ |
| Granular permission model       | `backend/internal/policy`      |
| Real-time spend caps            | `backend/internal/enforcement` |
| Revocation + emergency stop     | `backend/internal/enforcement` |
| Operator dashboard              | `frontend/`                    |
| Accuracy + latency benchmark    | `backend/internal/benchmark`   |


![Guardrail architecture](docs/architecture.svg)

## Stack

- **Backend** — Go 1.25+, chi, OPA (embedded Rego), pgx/v5, go-redis/v9, stdlib SSE
- **Frontend** — Vite, React, TypeScript, Tailwind CSS v4, TanStack Query, Recharts, lucide-react, Geist Sans/Mono
- **Infra** — Postgres 16 and Redis 7 via Docker Compose

No external services. No third-party API keys anywhere in this project.

## Prerequisites

- Go 1.25 or newer
- Node 20 or newer
- Docker (with Docker Desktop running)

## Demo
https://github.com/user-attachments/assets/650fab0f-697f-4f5b-8ec1-5f53c1cb93b8

## Running locally

**1. Environment** — a working `.env` is already present. To recreate it:

```bash
cp .env.example .env
```

**2. Datastores**

```bash
docker compose up -d
```

Brings up Postgres on `5432` and Redis on `6379`. Check with `docker compose ps`; stop with
`docker compose down` (add `-v` to also drop the data volumes).

**2b. Migrations** — `backend/migrations/` is mounted into the Postgres entrypoint, so migrations
apply automatically **only when the data volume is first created**. If you added the volume before a
migration existed, apply it by hand:

```bash
for f in backend/migrations/*.sql; do
  echo "applying $f"
  docker compose exec -T postgres psql -U guardrail -d guardrail -v ON_ERROR_STOP=1 < "$f"
done
```

Migrations are written to be idempotent, so re-applying them is safe. Or start clean with
`docker compose down -v && docker compose up -d`.

**2c. Seed data** (optional, recommended) — three agents with deliberately different scopes, so both
an allow and a deny are reachable immediately:

```bash
cd backend && go run ./cmd/seed
```

It prints each agent's ID and API key. Keys are stored hashed and cannot be read back, so re-running
the seed reuses the existing agents and their IDs but **rotates their API keys** — a key saved from
an earlier run stops working.

**3. Backend**

```bash
cd backend
go run ./cmd/server
```

Serves on `http://localhost:8080`. On startup it pings both Postgres and Redis and refuses to boot
if either is unreachable — a failed dependency is loud, not silent. On success:

```
guardrail: dependencies ready — postgres=connected redis=connected
guardrail: control plane listening on :8080
```

Verify with `curl http://localhost:8080/healthz`.

**4. Frontend**

```bash
cd frontend
npm install
npm run dev
```

Serves the dashboard on `http://localhost:5173`.

**5. Benchmark harness** — triggered from the dashboard's **Benchmarks** page, not a CLI. It runs
in-process against the real policy engine, revocation state and spend logic, and reports enforcement
accuracy plus p50/p95/p99 added latency. Runs never write to `audit_log` and never touch an agent's
real spend counter.

## API surface

Two planes, two credentials. Operator routes take `OPERATOR_AUTH_TOKEN`; the evaluate endpoint takes
the calling agent's own API key, since it represents an agent asking permission rather than an
operator configuring policy.

| Method | Path                       | Auth          | Purpose                                  |
| ------ | -------------------------- | ------------- | ---------------------------------------- |
| POST   | `/v1/agents`               | operator      | Create an agent; returns its API key once |
| GET    | `/v1/agents`               | operator      | List agents with their current scope      |
| GET    | `/v1/agents/{id}`          | operator      | One agent with its scope                  |
| GET    | `/v1/agents/{id}/spend`    | operator      | Today's cap, spend so far, and remaining  |
| PUT    | `/v1/agents/{id}/policy`   | operator      | Replace the agent's permission scope      |
| POST   | `/v1/agents/{id}/revoke`   | operator      | Halt one agent                            |
| POST   | `/v1/agents/{id}/unrevoke` | operator      | Restore one agent                         |
| POST   | `/v1/emergency-stop`       | operator      | Halt the entire fleet                     |
| POST   | `/v1/emergency-stop/clear` | operator      | Resume the fleet                          |
| GET    | `/v1/system-state`         | operator      | Current fleet kill-switch state           |
| GET    | `/v1/audit-log`            | operator      | Recent decisions, newest first            |
| POST   | `/v1/benchmarks/run`       | operator      | Run the harness; returns the summary      |
| GET    | `/v1/benchmarks`           | operator      | Past runs, most recent first              |
| POST   | `/v1/actions/evaluate`     | **agent key** | Evaluate one action; returns allow/deny   |

The evaluate endpoint derives the agent's identity from the API key. `agent_id` may be sent in the
body, but only as a cross-check — a mismatch is rejected with 403. An agent that could name any
`agent_id` could have its action judged against a more permissive agent's scope, which would defeat
the permission model.

Agent keys are returned once, at creation, and stored only as a SHA-256 digest (`agents.api_key_hash`).
They cannot be recovered afterwards — a lost key means creating a new agent or re-running the seed.

### Money and spend caps

Every monetary value in this API is **integer cents** (`amount_cents`, `spend_cap_cents`). Floats are
never accepted: an enforcement boundary compared with approximate arithmetic is not a boundary.

Each agent has a daily cap. `PUT /v1/agents/{id}/policy` replaces the entire policy, so omitting
`spend_cap_cents` sets it to 0 — and a cap of 0 means *no budget granted*, not unlimited, so every
action carrying a nonzero amount is denied.

Spend is counted per UTC day in Redis under `spend:{agent_id}:{YYYY-MM-DD}`. Budgets therefore reset
at 00:00 UTC with no scheduled job: tomorrow is simply a key that does not exist yet, and a missing
key reads as zero. The check-and-increment runs as a single Redis Lua script, so two concurrent
requests for the last of a budget can never both be admitted.

Actions with no amount (`read_balance` and friends) skip the spend check entirely — they neither
consume budget nor cost a Redis round-trip. A permission denial also short-circuits before the spend
check, so a rejected action never consumes budget.

### Revocation and emergency stop

Two independent kill switches: `revoked_at` on a single agent, and a fleet-wide
`system_state.emergency_stop_active`. Both are checked **first** in `Evaluate`, ahead of the
permission model and the spend cap — a halted agent's request is never evaluated on its merits, and
the halt path reaches a decision without compiling a Rego query or making a Redis round-trip.

Denial reasons distinguish the two: `fleet emergency stop active` vs `agent revoked: <reason>`. If
both are in force, the fleet-wide cause is reported, since it is the broader fact an operator needs
first.

Operator actions (`agent.revoke`, `agent.unrevoke`, `fleet.emergency_stop`, `fleet.resume`) are
written to the **same** hash-chained `audit_log` as agent decisions, under category `operator`, so
the log reads as one ordered history. Fleet-wide events carry `agent_id = NULL`. `GET
/v1/system-state` is read-only and writes no audit row.

Revoke and unrevoke are both idempotent — repeating either refreshes state rather than erroring, so
an operator reacting to an incident never has to track whether their first request landed.


## Configuration

All variables are documented in `.env.example` (root) and `frontend/.env.example`. The root file
covers `DATABASE_URL`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `REDIS_URL`, `PORT`,
`OPERATOR_AUTH_TOKEN` and `FRONTEND_URL`; the frontend file covers `VITE_API_BASE_URL`.

Guardrail authenticates operators with a single shared token by design — there are no user accounts and no tenancy. Rotate the dev token with `openssl rand -hex 32`.
