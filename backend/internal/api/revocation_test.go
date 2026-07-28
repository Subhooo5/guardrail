package api_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"

	"guardrail/backend/internal/api"
	"guardrail/backend/internal/audit"
	"guardrail/backend/internal/benchmark"
	"guardrail/backend/internal/enforcement"
	"guardrail/backend/internal/policy"
	"guardrail/backend/internal/spendcap"
	"guardrail/backend/internal/store"
)

const operatorToken = "test-operator-token"

// systemStateLockKey must match the key used by the enforcement package's
// tests: both flip the single global system_state row, and `go test ./...`
// runs packages in parallel.
const systemStateLockKey int64 = 0x677264746573746c // "grdtestl"

type harness struct {
	srv   *httptest.Server
	store *store.Store
	log   *audit.Log
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()

	dbURL, redisURL := os.Getenv("DATABASE_URL"), os.Getenv("REDIS_URL")
	if dbURL == "" || redisURL == "" {
		t.Skip("DATABASE_URL and REDIS_URL not set; skipping api tests")
	}

	st, err := store.Open(ctx, dbURL, redisURL)
	if err != nil {
		t.Skipf("dependencies unreachable: %v", err)
	}
	t.Cleanup(st.Close)

	// Serialise every test in this file against the enforcement package's
	// emergency-stop tests, and restore the switch afterwards.
	conn, err := st.DB.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire conn: %v", err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, systemStateLockKey); err != nil {
		conn.Release()
		t.Fatalf("lock: %v", err)
	}
	t.Cleanup(func() {
		_, _ = st.DB.Exec(ctx, `UPDATE system_state SET emergency_stop_active = false,
		                        activated_at = NULL, activated_reason = NULL WHERE id = true`)
		_, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, systemStateLockKey)
		conn.Release()
	})

	engine, err := policy.New(ctx)
	if err != nil {
		t.Fatalf("compile policy: %v", err)
	}
	auditLog := audit.New(st.DB)
	limiter := spendcap.New(st.Redis)
	router := api.NewRouter(st, enforcement.New(st.DB, engine, auditLog, limiter), auditLog, limiter,
		benchmark.New(st.DB, engine, limiter), api.Config{OperatorToken: operatorToken})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &harness{srv: srv, store: st, log: auditLog}
}

func (h *harness) do(t *testing.T, method, path string, body any) (*http.Response, map[string]any) {
	t.Helper()

	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			t.Fatalf("marshal body: %v", err)
		}
	}

	req, err := http.NewRequest(method, h.srv.URL+path, bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+operatorToken)
	req.Header.Set("Content-Type", "application/json")

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	t.Cleanup(func() { res.Body.Close() })

	decoded := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&decoded)
	return res, decoded
}

func (h *harness) newAgent(t *testing.T) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	keyHash := sha256.Sum256([]byte("gr_agent_test_" + uuid.NewString()))

	var id uuid.UUID
	if err := h.store.DB.QueryRow(ctx,
		`INSERT INTO agents (name, api_key_hash) VALUES ($1, $2) RETURNING id`,
		"api-test-"+uuid.NewString(), hex.EncodeToString(keyHash[:]),
	).Scan(&id); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	// Audit rows are never deleted — see the note in the audit package's tests.
	return id
}

// latestAuditRow returns the newest entry, which is the one the call just made.
func (h *harness) latestAuditRow(t *testing.T) audit.Entry {
	t.Helper()
	entries, err := h.log.List(context.Background(), 1)
	if err != nil {
		t.Fatalf("list audit log: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("audit log is empty")
	}
	return entries[0]
}

func TestRevokeAndUnrevokeWriteAuditRows(t *testing.T) {
	h := newHarness(t)
	agentID := h.newAgent(t)

	res, body := h.do(t, http.MethodPost, "/v1/agents/"+agentID.String()+"/revoke",
		map[string]string{"reason": "credentials leaked"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("revoke: status %d (%v)", res.StatusCode, body)
	}
	if body["revoked"] != true {
		t.Errorf("revoked = %v, want true", body["revoked"])
	}

	entry := h.latestAuditRow(t)
	if entry.Action != "agent.revoke" {
		t.Errorf("action = %q, want agent.revoke", entry.Action)
	}
	if entry.Category != "operator" {
		t.Errorf("category = %q, want operator", entry.Category)
	}
	if entry.Decision != audit.DecisionAllow {
		t.Errorf("decision = %q, want allow", entry.Decision)
	}
	if entry.Reason != "credentials leaked" {
		t.Errorf("reason = %q, want the operator's reason", entry.Reason)
	}
	if entry.AgentID == nil || *entry.AgentID != agentID {
		t.Errorf("agent_id = %v, want the target agent", entry.AgentID)
	}

	res, body = h.do(t, http.MethodPost, "/v1/agents/"+agentID.String()+"/unrevoke",
		map[string]string{"reason": "false alarm"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("unrevoke: status %d (%v)", res.StatusCode, body)
	}
	if body["revoked_at"] != nil {
		t.Errorf("revoked_at = %v, want null", body["revoked_at"])
	}

	entry = h.latestAuditRow(t)
	if entry.Action != "agent.unrevoke" {
		t.Errorf("action = %q, want agent.unrevoke", entry.Action)
	}
	if entry.Reason != "false alarm" {
		t.Errorf("reason = %q, want the operator's reason", entry.Reason)
	}
}

// Repeating either call must not error — an operator reacting to an incident
// should not have to track whether their first request landed.
func TestRevokeAndUnrevokeAreIdempotent(t *testing.T) {
	h := newHarness(t)
	agentID := h.newAgent(t)
	path := "/v1/agents/" + agentID.String()

	for i, reason := range []string{"first", "second"} {
		res, body := h.do(t, http.MethodPost, path+"/revoke", map[string]string{"reason": reason})
		if res.StatusCode != http.StatusOK {
			t.Fatalf("revoke #%d: status %d (%v)", i+1, res.StatusCode, body)
		}
	}
	// The second revoke refreshed the reason rather than being rejected.
	var storedReason string
	if err := h.store.DB.QueryRow(context.Background(),
		`SELECT revoked_reason FROM agents WHERE id = $1`, agentID).Scan(&storedReason); err != nil {
		t.Fatalf("read reason: %v", err)
	}
	if storedReason != "second" {
		t.Errorf("revoked_reason = %q, want the most recent reason", storedReason)
	}

	for i := range 2 {
		res, body := h.do(t, http.MethodPost, path+"/unrevoke", map[string]string{"reason": "clear"})
		if res.StatusCode != http.StatusOK {
			t.Fatalf("unrevoke #%d: status %d (%v)", i+1, res.StatusCode, body)
		}
	}
}

func TestRevokeUnknownAgentIs404(t *testing.T) {
	h := newHarness(t)
	missing := uuid.New().String()

	for _, path := range []string{"/v1/agents/" + missing + "/revoke", "/v1/agents/" + missing + "/unrevoke"} {
		res, _ := h.do(t, http.MethodPost, path, map[string]string{"reason": "x"})
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, res.StatusCode)
		}
	}
}

func TestEmergencyStopLifecycle(t *testing.T) {
	h := newHarness(t)

	res, body := h.do(t, http.MethodPost, "/v1/emergency-stop",
		map[string]string{"reason": "runaway fleet"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("emergency-stop: status %d (%v)", res.StatusCode, body)
	}
	if body["emergency_stop_active"] != true {
		t.Errorf("emergency_stop_active = %v, want true", body["emergency_stop_active"])
	}
	if body["activated_reason"] != "runaway fleet" {
		t.Errorf("activated_reason = %v, want the operator's reason", body["activated_reason"])
	}

	entry := h.latestAuditRow(t)
	if entry.Action != "fleet.emergency_stop" {
		t.Errorf("action = %q, want fleet.emergency_stop", entry.Action)
	}
	// The defining property of a fleet event: it belongs to no single agent.
	if entry.AgentID != nil {
		t.Errorf("agent_id = %v, want NULL for a fleet-wide event", *entry.AgentID)
	}
	if entry.Category != "operator" || entry.Decision != audit.DecisionAllow {
		t.Errorf("got (%q, %q), want (operator, allow)", entry.Category, entry.Decision)
	}

	// GET reflects it without writing an audit row.
	before := h.latestAuditRow(t).ID
	res, body = h.do(t, http.MethodGet, "/v1/system-state", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("system-state: status %d", res.StatusCode)
	}
	if body["emergency_stop_active"] != true {
		t.Errorf("system-state reported %v, want true", body["emergency_stop_active"])
	}
	if h.latestAuditRow(t).ID != before {
		t.Error("GET /v1/system-state wrote an audit row; it must be read-only")
	}

	res, body = h.do(t, http.MethodPost, "/v1/emergency-stop/clear",
		map[string]string{"reason": "incident resolved"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("clear: status %d (%v)", res.StatusCode, body)
	}
	if body["emergency_stop_active"] != false {
		t.Errorf("emergency_stop_active = %v, want false", body["emergency_stop_active"])
	}
	if body["activated_at"] != nil || body["activated_reason"] != nil {
		t.Errorf("clear left activated_at=%v reason=%v, want both null", body["activated_at"], body["activated_reason"])
	}

	entry = h.latestAuditRow(t)
	if entry.Action != "fleet.resume" {
		t.Errorf("action = %q, want fleet.resume", entry.Action)
	}
	if entry.AgentID != nil {
		t.Errorf("agent_id = %v, want NULL", *entry.AgentID)
	}
}

// Operator actions join the same chain as agent decisions — not a parallel one.
func TestOperatorActionsPreserveHashChain(t *testing.T) {
	h := newHarness(t)
	agentID := h.newAgent(t)
	path := "/v1/agents/" + agentID.String()

	// Interleave all four operator actions, mixing per-agent and fleet-wide.
	h.do(t, http.MethodPost, path+"/revoke", map[string]string{"reason": "chain test"})
	h.do(t, http.MethodPost, "/v1/emergency-stop", map[string]string{"reason": "chain test"})
	h.do(t, http.MethodPost, path+"/unrevoke", map[string]string{"reason": "chain test"})
	h.do(t, http.MethodPost, "/v1/emergency-stop/clear", map[string]string{"reason": "chain test"})

	entries, err := h.log.List(context.Background(), 500)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) < 4 {
		t.Fatalf("expected at least the 4 operator rows, got %d", len(entries))
	}
	slices.Reverse(entries) // oldest-first

	// Anchor on the window's first entry rather than requiring genesis, then
	// walk forward: each row must chain to its predecessor and rehash to its
	// stored value.
	prev := entries[0].PrevHash
	for i, e := range entries {
		if e.PrevHash != prev {
			t.Fatalf("chain broken at index %d (%s): prev_hash %q, expected %q", i, e.ID, e.PrevHash, prev)
		}
		var amountCents, capCents, spentAfterCents *int64
		if e.Spend != nil {
			amountCents = &e.Spend.AmountCents
			capCents = &e.Spend.CapCents
			spentAfterCents = e.Spend.SpentAfterCents
		}
		want := audit.ComputeHash(e.PrevHash, e.AgentID, e.Action, e.Category, e.Decision, e.Reason, e.CreatedAt,
			amountCents, capCents, spentAfterCents)
		if want != e.Hash {
			t.Fatalf("entry %s (%s) does not recompute: stored %s, computed %s", e.ID, e.Action, e.Hash, want)
		}
		prev = e.Hash
	}
	t.Logf("verified %d entries spanning agent decisions and operator actions", len(entries))
}

func TestOperatorRoutesRequireTheOperatorToken(t *testing.T) {
	h := newHarness(t)

	for _, path := range []string{"/v1/emergency-stop", "/v1/emergency-stop/clear"} {
		req, err := http.NewRequest(http.MethodPost, h.srv.URL+path, bytes.NewReader([]byte(`{"reason":"x"}`)))
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without a token: status %d, want 401", path, res.StatusCode)
		}
	}
}
