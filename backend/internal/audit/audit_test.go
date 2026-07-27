package audit_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"guardrail/backend/internal/audit"
)

// newLog connects to the database named by DATABASE_URL. These tests exercise
// the hash chain against real Postgres, because the property under test — that
// concurrent appends cannot fork the chain — only exists at the database level.
func newLog(t *testing.T) (*audit.Log, *pgxpool.Pool) {
	t.Helper()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; skipping audit chain tests")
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

	return audit.New(db), db
}

// chainLockKey serialises every test package that appends to the audit log.
// The chain is a single global sequence, and `go test ./...` runs packages in
// parallel — without this, a chain walk can observe another package's
// half-written run.
const chainLockKey int64 = 0x677264746573746c // "grdtestl"

// lockChain holds the shared lock for the duration of one test.
func lockChain(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire conn: %v", err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, chainLockKey); err != nil {
		conn.Release()
		t.Fatalf("lock: %v", err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, chainLockKey)
		conn.Release()
	})
}

// seedAgent creates a throwaway agent to satisfy the audit_log foreign key.
// Keys are stored hashed, so the fixture inserts a digest rather than a raw key.
func seedAgent(t *testing.T, db *pgxpool.Pool) uuid.UUID {
	t.Helper()
	keyHash := sha256.Sum256([]byte("gr_agent_test_" + uuid.NewString()))

	var id uuid.UUID
	err := db.QueryRow(context.Background(),
		`INSERT INTO agents (name, api_key_hash) VALUES ($1, $2) RETURNING id`,
		"test-"+uuid.NewString(), hex.EncodeToString(keyHash[:]),
	).Scan(&id)
	if err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	// The audit log is append-only: deleting rows is the exact tampering the
	// chain exists to detect, and would leave a permanent hole in it. The agent
	// row is left behind too, since the foreign key depends on it.
	_ = id
	return id
}

// hashOf recomputes an entry's hash, including its optional spend fields.
func hashOf(e audit.Entry) string {
	var amountCents, capCents, spentAfterCents *int64
	if e.Spend != nil {
		amountCents = &e.Spend.AmountCents
		capCents = &e.Spend.CapCents
		spentAfterCents = e.Spend.SpentAfterCents
	}
	return audit.ComputeHash(e.PrevHash, e.AgentID, e.Action, e.Category, e.Decision, e.Reason, e.CreatedAt,
		amountCents, capCents, spentAfterCents)
}

func ptr(v int64) *int64 { return &v }

func TestVerifyDetectsTampering(t *testing.T) {
	entries := []audit.Entry{}
	prev := ""
	agentID := uuid.New()

	// A mix of spend and non-spend actions, so the chain covers both the
	// present and absent forms of the optional fields.
	specs := []struct {
		action string
		spend  *audit.SpendContext
	}{
		{"transfer", &audit.SpendContext{AmountCents: 6000, CapCents: 10000, SpentAfterCents: ptr(6000)}},
		{"read_balance", nil},
		{"settle", &audit.SpendContext{AmountCents: 2500, CapCents: 10000, SpentAfterCents: nil}},
	}

	for _, spec := range specs {
		e := audit.Entry{
			ID:       uuid.New(),
			AgentID:  &agentID,
			Action:   spec.action,
			Category: "payments",
			Decision: audit.DecisionAllow,
			Reason:   "test",
			PrevHash: prev,
			Spend:    spec.spend,
		}
		e.Hash = hashOf(e)
		prev = e.Hash
		entries = append(entries, e)
	}

	if err := audit.Verify(entries); err != nil {
		t.Fatalf("freshly built chain should verify, got: %v", err)
	}

	// Rewrite history: flip a past decision from allow to deny.
	tampered := slices.Clone(entries)
	tampered[1].Decision = audit.DecisionDeny
	if err := audit.Verify(tampered); err == nil {
		t.Fatal("Verify accepted a chain whose middle entry was altered")
	}

	// Remove an entry entirely.
	truncated := slices.Concat(entries[:1], entries[2:])
	if err := audit.Verify(truncated); err == nil {
		t.Fatal("Verify accepted a chain with an entry removed")
	}

	// The point of this fix: the spend fields are now covered by the hash.
	// Each of these edits used to slip through Verify untouched.
	t.Run("detects an edited amount", func(t *testing.T) {
		edited := slices.Clone(entries)
		spend := *edited[0].Spend
		spend.AmountCents = 1
		edited[0].Spend = &spend
		if err := audit.Verify(edited); err == nil {
			t.Fatal("Verify accepted a chain whose amount_cents was rewritten")
		}
	})

	t.Run("detects an edited cap", func(t *testing.T) {
		edited := slices.Clone(entries)
		spend := *edited[0].Spend
		spend.CapCents = 999999
		edited[0].Spend = &spend
		if err := audit.Verify(edited); err == nil {
			t.Fatal("Verify accepted a chain whose spend_cap_cents was rewritten")
		}
	})

	t.Run("detects an edited spent_after", func(t *testing.T) {
		edited := slices.Clone(entries)
		spend := *edited[0].Spend
		spend.SpentAfterCents = ptr(0)
		edited[0].Spend = &spend
		if err := audit.Verify(edited); err == nil {
			t.Fatal("Verify accepted a chain whose spent_after_cents was rewritten")
		}
	})

	// "absent" must hash differently from "zero" — otherwise a permission
	// denial (spend check never ran) could be recast as a spend of nothing.
	t.Run("distinguishes absent from zero", func(t *testing.T) {
		edited := slices.Clone(entries)
		spend := *edited[2].Spend // SpentAfterCents is nil on this one
		spend.SpentAfterCents = ptr(0)
		edited[2].Spend = &spend
		if err := audit.Verify(edited); err == nil {
			t.Fatal("Verify treated an absent spent_after_cents as equal to zero")
		}
	})

	// Dropping the whole spend block must also break the chain.
	t.Run("detects a removed spend block", func(t *testing.T) {
		edited := slices.Clone(entries)
		edited[0].Spend = nil
		if err := audit.Verify(edited); err == nil {
			t.Fatal("Verify accepted a chain with its spend context stripped")
		}
	})
}

// The chain must survive concurrent appends. Without serialisation, two
// appenders read the same head and both commit to it, forking the chain.
func TestAppendIsSerialisedUnderConcurrency(t *testing.T) {
	log, db := newLog(t)
	agentID := seedAgent(t, db)

	const writers = 24
	var wg sync.WaitGroup
	errs := make(chan error, writers)

	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			decision := audit.DecisionAllow
			if i%2 == 0 {
				decision = audit.DecisionDeny
			}
			if _, err := log.Append(context.Background(), &agentID, "transfer", "payments", decision, "concurrent test", nil); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("append: %v", err)
	}

	// Read back just this agent's entries and confirm they form an unbroken
	// run: every prev_hash matches the preceding entry's hash, and every hash
	// still recomputes from its contents.
	all, err := log.List(context.Background(), 500)
	if err != nil {
		t.Fatalf("list: %v", err)
	}

	mine := []audit.Entry{}
	for _, e := range all {
		if e.AgentID != nil && *e.AgentID == agentID {
			mine = append(mine, e)
		}
	}
	if len(mine) != writers {
		t.Fatalf("expected %d entries, got %d", writers, len(mine))
	}

	slices.Reverse(mine) // List returns newest-first; verify oldest-first.

	hashes := map[string]bool{}
	for _, e := range mine {
		if hashes[e.Hash] {
			t.Fatalf("duplicate hash %s — the chain forked", e.Hash)
		}
		hashes[e.Hash] = true

		want := hashOf(e)
		if want != e.Hash {
			t.Fatalf("entry %s does not recompute: stored %s, computed %s", e.ID, e.Hash, want)
		}
	}

	// Each entry after the first must chain to its predecessor.
	for i := 1; i < len(mine); i++ {
		if mine[i].PrevHash != mine[i-1].Hash {
			t.Fatalf("chain broken between index %d and %d: prev_hash %s != %s",
				i-1, i, mine[i].PrevHash, mine[i-1].Hash)
		}
	}
}

// The live chain, whatever is in it, must verify end to end.
func TestLiveChainVerifies(t *testing.T) {
	log, _ := newLog(t)

	entries, err := log.List(context.Background(), 500)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) == 0 {
		t.Skip("audit log is empty")
	}

	slices.Reverse(entries) // oldest-first

	// The window may start mid-chain, so anchor on the first entry's own
	// prev_hash rather than requiring the genesis entry to be present.
	prev := entries[0].PrevHash
	for i, e := range entries {
		if e.PrevHash != prev {
			t.Fatalf("chain broken at index %d (%s): prev_hash %q, expected %q", i, e.ID, e.PrevHash, prev)
		}
		want := hashOf(e)
		if want != e.Hash {
			t.Fatalf("entry %s does not recompute: stored %s, computed %s", e.ID, e.Hash, want)
		}
		prev = e.Hash
	}
	t.Logf("verified %d live audit entries", len(entries))
}
