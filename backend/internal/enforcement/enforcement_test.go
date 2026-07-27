package enforcement_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"guardrail/backend/internal/audit"
	"guardrail/backend/internal/enforcement"
	"guardrail/backend/internal/policy"
	"guardrail/backend/internal/spendcap"
)

// systemStateLockKey serialises tests that flip the fleet-wide kill switch.
//
// system_state is a single global row, and `go test ./...` runs packages in
// parallel — without this, the api package's emergency-stop tests and this
// package's could interleave and see each other's state.
const systemStateLockKey int64 = 0x677264746573746c // "grdtestl"

// lockChain serialises this package against every other that appends to the
// single global audit chain.
func lockChain(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire conn: %v", err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, systemStateLockKey); err != nil {
		conn.Release()
		t.Fatalf("lock: %v", err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, systemStateLockKey)
		conn.Release()
	})
}

func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; skipping enforcement tests")
	}
	db, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := db.Ping(context.Background()); err != nil {
		db.Close()
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(db.Close)
	lockChain(t, db)
	return db
}

// newAgent creates a scoped agent. It is left in place afterwards: its audit
// rows outlive the test, and the foreign key depends on the agent row.
func newAgent(t *testing.T, db *pgxpool.Pool, actions, categories []string, capCents int64) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	keyHash := sha256.Sum256([]byte("gr_agent_test_" + uuid.NewString()))

	var id uuid.UUID
	if err := db.QueryRow(ctx,
		`INSERT INTO agents (name, api_key_hash) VALUES ($1, $2) RETURNING id`,
		"enf-test-"+uuid.NewString(), hex.EncodeToString(keyHash[:]),
	).Scan(&id); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO agent_policies (agent_id, allowed_actions, allowed_categories, spend_cap_cents)
		 VALUES ($1, $2, $3, $4)`, id, actions, categories, capCents); err != nil {
		t.Fatalf("set policy: %v", err)
	}

	// Audit rows are never deleted — see the note in the audit package's tests.
	return id
}

// setEmergencyStop flips the fleet switch under a lock, restoring it after.
func setEmergencyStop(t *testing.T, db *pgxpool.Pool, active bool) {
	t.Helper()
	ctx := context.Background()

	// newDB already holds the shared lock; just restore the switch afterwards.
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `UPDATE system_state SET emergency_stop_active = false,
		                     activated_at = NULL, activated_reason = NULL WHERE id = true`)
	})

	if _, err := db.Exec(ctx,
		`UPDATE system_state SET emergency_stop_active = $1, activated_at = now(),
		 activated_reason = 'test' WHERE id = true`, active); err != nil {
		t.Fatalf("set emergency stop: %v", err)
	}
}

func revoke(t *testing.T, db *pgxpool.Pool, id uuid.UUID, reason string) {
	t.Helper()
	if _, err := db.Exec(context.Background(),
		`UPDATE agents SET revoked_at = now(), revoked_reason = $2 WHERE id = $1`, id, reason); err != nil {
		t.Fatalf("revoke: %v", err)
	}
}

// haltedEvaluator is built with a nil policy engine and a nil spend limiter.
//
// This is the assertion, not a shortcut: if Evaluate ever reaches Rego or Redis
// on a halted path, it dereferences a nil pointer and the test panics. A halt
// must short-circuit before either is touched.
func haltedEvaluator(db *pgxpool.Pool) *enforcement.Evaluator {
	return enforcement.New(db, nil, audit.New(db), nil)
}

func TestEmergencyStopShortCircuitsBeforeRegoOrRedis(t *testing.T) {
	db := newDB(t)
	agentID := newAgent(t, db, []string{"transfer"}, []string{"payments"}, 100000)
	setEmergencyStop(t, db, true)

	res, err := haltedEvaluator(db).Evaluate(context.Background(), agentID,
		policy.Request{Action: "transfer", Category: "payments", AmountCents: 5000})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if res.Decision != audit.DecisionDeny {
		t.Errorf("decision = %q, want deny", res.Decision)
	}
	if res.Reason != "fleet emergency stop active" {
		t.Errorf("reason = %q, want the fleet-wide explanation", res.Reason)
	}
}

func TestRevokedAgentShortCircuitsBeforeRegoOrRedis(t *testing.T) {
	db := newDB(t)
	agentID := newAgent(t, db, []string{"transfer"}, []string{"payments"}, 100000)
	revoke(t, db, agentID, "key suspected leaked")

	res, err := haltedEvaluator(db).Evaluate(context.Background(), agentID,
		policy.Request{Action: "transfer", Category: "payments", AmountCents: 5000})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if res.Decision != audit.DecisionDeny {
		t.Errorf("decision = %q, want deny", res.Decision)
	}
	if res.Reason != "agent revoked: key suspected leaked" {
		t.Errorf("reason = %q, want it to name the revocation reason", res.Reason)
	}
}

// The two halts must be distinguishable: an operator seeing a denial needs to
// know whether one agent is in trouble or the whole fleet is stopped.
func TestHaltReasonsAreDistinct(t *testing.T) {
	db := newDB(t)
	ctx := context.Background()

	revokedAgent := newAgent(t, db, []string{"transfer"}, []string{"payments"}, 100000)
	revoke(t, db, revokedAgent, "manual review")

	revokedRes, err := haltedEvaluator(db).Evaluate(ctx, revokedAgent,
		policy.Request{Action: "transfer", Category: "payments"})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	setEmergencyStop(t, db, true)
	healthyAgent := newAgent(t, db, []string{"transfer"}, []string{"payments"}, 100000)
	stoppedRes, err := haltedEvaluator(db).Evaluate(ctx, healthyAgent,
		policy.Request{Action: "transfer", Category: "payments"})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	if revokedRes.Reason == stoppedRes.Reason {
		t.Fatalf("both halts produced the same reason %q", revokedRes.Reason)
	}
	if !strings.Contains(revokedRes.Reason, "revoked") {
		t.Errorf("per-agent reason = %q, want it to mention revocation", revokedRes.Reason)
	}
	if !strings.Contains(stoppedRes.Reason, "emergency stop") {
		t.Errorf("fleet reason = %q, want it to mention the emergency stop", stoppedRes.Reason)
	}

	// With both in force, the fleet-wide cause is the one reported.
	bothRes, err := haltedEvaluator(db).Evaluate(ctx, revokedAgent,
		policy.Request{Action: "transfer", Category: "payments"})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if bothRes.Reason != "fleet emergency stop active" {
		t.Errorf("reason = %q, want the fleet-wide cause to take precedence", bothRes.Reason)
	}
}

// A halted decision is still recorded. A denial nobody can audit is not much
// better than no enforcement at all.
func TestHaltedDecisionIsAudited(t *testing.T) {
	db := newDB(t)
	ctx := context.Background()
	agentID := newAgent(t, db, []string{"transfer"}, []string{"payments"}, 100000)
	revoke(t, db, agentID, "audited halt")

	res, err := haltedEvaluator(db).Evaluate(ctx, agentID,
		policy.Request{Action: "transfer", Category: "payments", AmountCents: 4200})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}

	var (
		decision, reason string
		amountCents      *int64
		spentAfter       *int64
	)
	if err := db.QueryRow(ctx,
		`SELECT decision, reason, amount_cents, spent_after_cents FROM audit_log WHERE id = $1`,
		res.EntryID).Scan(&decision, &reason, &amountCents, &spentAfter); err != nil {
		t.Fatalf("read audit row: %v", err)
	}
	if decision != "deny" || reason != "agent revoked: audited halt" {
		t.Errorf("audit row = (%q, %q), want the revocation denial", decision, reason)
	}
	// The attempted amount is recorded, but no budget was consumed.
	if amountCents == nil || *amountCents != 4200 {
		t.Errorf("amount_cents = %v, want 4200", amountCents)
	}
	if spentAfter != nil {
		t.Errorf("spent_after_cents = %v, want NULL — the spend check must not have run", *spentAfter)
	}
}

// Tasks 1 and 2 must behave exactly as before for an agent that is neither
// revoked nor covered by a fleet stop.
func TestUnhaltedPipelineIsUnchanged(t *testing.T) {
	db := newDB(t)
	ctx := context.Background()

	engine, err := policy.New(ctx)
	if err != nil {
		t.Fatalf("compile policy: %v", err)
	}
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		t.Skip("REDIS_URL not set")
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("parse REDIS_URL: %v", err)
	}
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { rdb.Close() })

	ev := enforcement.New(db, engine, audit.New(db), spendcap.New(rdb))
	agentID := newAgent(t, db, []string{"transfer"}, []string{"payments"}, 10000)

	t.Run("permission allow still allows", func(t *testing.T) {
		res, err := ev.Evaluate(ctx, agentID, policy.Request{Action: "transfer", Category: "payments"})
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if res.Decision != audit.DecisionAllow {
			t.Errorf("decision = %q, want allow (%s)", res.Decision, res.Reason)
		}
	})

	t.Run("permission denial still denies with its own reason", func(t *testing.T) {
		res, err := ev.Evaluate(ctx, agentID, policy.Request{Action: "wire", Category: "payments"})
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if res.Decision != audit.DecisionDeny {
			t.Errorf("decision = %q, want deny", res.Decision)
		}
		if !strings.Contains(res.Reason, "not in the agent's allowed actions") {
			t.Errorf("reason = %q, want the permission-model explanation", res.Reason)
		}
	})

	t.Run("spend cap still denies past the budget", func(t *testing.T) {
		if _, err := ev.Evaluate(ctx, agentID, policy.Request{
			Action: "transfer", Category: "payments", AmountCents: 9000}); err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		res, err := ev.Evaluate(ctx, agentID, policy.Request{
			Action: "transfer", Category: "payments", AmountCents: 9000})
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if res.Decision != audit.DecisionDeny {
			t.Errorf("decision = %q, want deny", res.Decision)
		}
		if !strings.Contains(res.Reason, "spend cap exceeded") {
			t.Errorf("reason = %q, want the spend-cap explanation", res.Reason)
		}
	})
}

func TestUnknownAgentIsStillAnError(t *testing.T) {
	db := newDB(t)
	_, err := haltedEvaluator(db).Evaluate(context.Background(), uuid.New(),
		policy.Request{Action: "transfer", Category: "payments"})
	if !errors.Is(err, enforcement.ErrAgentNotFound) {
		t.Fatalf("err = %v, want ErrAgentNotFound", err)
	}
}
