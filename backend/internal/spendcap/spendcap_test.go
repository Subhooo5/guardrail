package spendcap_test

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"guardrail/backend/internal/spendcap"
)

// newLimiter connects to the Redis named by REDIS_URL. The atomicity these
// tests check is a property of Redis script execution, so a fake would test
// nothing.
func newLimiter(t *testing.T) *spendcap.Limiter {
	t.Helper()

	url := os.Getenv("REDIS_URL")
	if url == "" {
		t.Skip("REDIS_URL not set; skipping spend cap tests")
	}
	opts, err := redis.ParseURL(url)
	if err != nil {
		t.Fatalf("parse REDIS_URL: %v", err)
	}

	rdb := redis.NewClient(opts)
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		rdb.Close()
		t.Skipf("redis unreachable: %v", err)
	}
	t.Cleanup(func() { rdb.Close() })

	return spendcap.New(rdb)
}

// Each test uses a fresh agent ID, so its counter key is unique and no cleanup
// between tests is needed.
func TestCheckAndSpend(t *testing.T) {
	limiter := newLimiter(t)
	ctx := context.Background()

	t.Run("allows a spend under the cap", func(t *testing.T) {
		agent := uuid.New()
		allowed, spent, err := limiter.CheckAndSpend(ctx, agent, 300, 1000)
		if err != nil {
			t.Fatalf("CheckAndSpend: %v", err)
		}
		if !allowed {
			t.Error("expected allow")
		}
		if spent != 300 {
			t.Errorf("spent = %d, want 300", spent)
		}
	})

	t.Run("allows a spend that lands exactly on the cap", func(t *testing.T) {
		agent := uuid.New()
		allowed, spent, err := limiter.CheckAndSpend(ctx, agent, 1000, 1000)
		if err != nil {
			t.Fatalf("CheckAndSpend: %v", err)
		}
		if !allowed {
			t.Error("expected allow: spending exactly the cap is within budget")
		}
		if spent != 1000 {
			t.Errorf("spent = %d, want 1000", spent)
		}
	})

	t.Run("denies a spend that would cross the cap", func(t *testing.T) {
		agent := uuid.New()
		if _, _, err := limiter.CheckAndSpend(ctx, agent, 900, 1000); err != nil {
			t.Fatalf("CheckAndSpend: %v", err)
		}

		allowed, spent, err := limiter.CheckAndSpend(ctx, agent, 200, 1000)
		if err != nil {
			t.Fatalf("CheckAndSpend: %v", err)
		}
		if allowed {
			t.Error("expected deny: 900 + 200 exceeds 1000")
		}
		// A denied attempt must not consume budget.
		if spent != 900 {
			t.Errorf("spent = %d, want 900 — a denied spend changed the total", spent)
		}
	})

	t.Run("denies any nonzero spend against a zero cap", func(t *testing.T) {
		agent := uuid.New()
		allowed, spent, err := limiter.CheckAndSpend(ctx, agent, 1, 0)
		if err != nil {
			t.Fatalf("CheckAndSpend: %v", err)
		}
		if allowed {
			t.Error("expected deny: no budget has been granted")
		}
		if spent != 0 {
			t.Errorf("spent = %d, want 0", spent)
		}
	})

	t.Run("reports spend without committing", func(t *testing.T) {
		agent := uuid.New()
		if _, _, err := limiter.CheckAndSpend(ctx, agent, 450, 1000); err != nil {
			t.Fatalf("CheckAndSpend: %v", err)
		}

		spent, err := limiter.Spent(ctx, agent)
		if err != nil {
			t.Fatalf("Spent: %v", err)
		}
		if spent != 450 {
			t.Errorf("Spent = %d, want 450", spent)
		}
	})
	t.Run("rejects a negative amount without touching the counter", func(t *testing.T) {
		agent := uuid.New()
		if _, _, err := limiter.CheckAndSpend(ctx, agent, 700, 1000); err != nil {
			t.Fatalf("CheckAndSpend: %v", err)
		}

		allowed, _, err := limiter.CheckAndSpend(ctx, agent, -500, 1000)
		if err == nil {
			t.Fatal("expected an error for a negative amount")
		}
		if allowed {
			t.Error("a rejected negative amount must not report allowed")
		}

		spent, err := limiter.Spent(ctx, agent)
		if err != nil {
			t.Fatalf("Spent: %v", err)
		}
		if spent != 700 {
			t.Errorf("spent = %d, want 700 — a negative amount refunded budget", spent)
		}
	})

	t.Run("treats an agent that has never spent as zero", func(t *testing.T) {
		spent, err := limiter.Spent(ctx, uuid.New())
		if err != nil {
			t.Fatalf("Spent on a missing key should not error: %v", err)
		}
		if spent != 0 {
			t.Errorf("Spent = %d, want 0", spent)
		}
	})
}

func TestCheckAndSpendIsAtomicAtTheCapBoundary(t *testing.T) {
	limiter := newLimiter(t)
	ctx := context.Background()
	agent := uuid.New()

	// 20 concurrent requests of 100 against a cap of 1000: exactly 10 can fit.
	const (
		concurrent = 20
		amount     = 100
		capCents   = 1000
		wantAllows = capCents / amount
	)

	var (
		allows atomic.Int64
		wg     sync.WaitGroup
		errs   = make(chan error, concurrent)
	)

	for range concurrent {
		wg.Add(1)
		go func() {
			defer wg.Done()
			allowed, _, err := limiter.CheckAndSpend(ctx, agent, amount, capCents)
			if err != nil {
				errs <- err
				return
			}
			if allowed {
				allows.Add(1)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("CheckAndSpend: %v", err)
	}

	if got := allows.Load(); got != wantAllows {
		t.Errorf("allowed %d requests, want exactly %d", got, wantAllows)
	}

	// The committed total is the real proof: it must never exceed the cap.
	spent, err := limiter.Spent(ctx, agent)
	if err != nil {
		t.Fatalf("Spent: %v", err)
	}
	if spent > capCents {
		t.Errorf("spent %d exceeds cap %d — concurrent requests overspent the budget", spent, capCents)
	}
	if spent != wantAllows*amount {
		t.Errorf("spent = %d, want %d", spent, wantAllows*amount)
	}
}
