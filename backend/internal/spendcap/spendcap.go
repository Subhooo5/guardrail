// Package spendcap enforces per-agent daily budget limits (task 2).
//
// The check is deliberately a separate concern from the permission model:
// policy answers "may this agent ever do this?", spendcap answers "can it
// afford to right now?". The first is a static rule, the second is a race
// against every other request the same agent has in flight.
package spendcap

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// windowTTL keeps a day's counter around well past midnight UTC, so a late
// audit or dashboard read can still see the window that just closed. It is not
// what resets the budget — see keyFor.
const windowTTL = 172800 // 48h in seconds

// checkAndSpend reads the current total, compares it against the cap, and
// increments — all inside one Redis execution.
var checkAndSpend = redis.NewScript(`
local key = KEYS[1]
local amount = tonumber(ARGV[1])
local cap = tonumber(ARGV[2])
local current = tonumber(redis.call('GET', key) or "0")
if current + amount > cap then
  return {0, current}
end
local newTotal = redis.call('INCRBY', key, amount)
redis.call('EXPIRE', key, 172800)
return {1, newTotal}
`)

// Limiter enforces daily spend caps against Redis.
type Limiter struct {
	rdb *redis.Client
}

// New returns a Limiter using the process's existing Redis client.
func New(rdb *redis.Client) *Limiter {
	return &Limiter{rdb: rdb}
}

// keyFor names the counter for one agent's current UTC day.
//
// The date in the key is what makes the budget reset with no scheduled job:
// at 00:00 UTC every agent starts addressing a key that does not exist yet, and
// a missing key reads as zero spent.
func keyFor(agentID uuid.UUID, at time.Time) string {
	return fmt.Sprintf("spend:%s:%s", agentID, at.UTC().Format("2006-01-02"))
}

// keyForNamespaced names a counter that is deliberately not the agent's real one.
func keyForNamespaced(namespace string, agentID uuid.UUID, at time.Time) string {
	return fmt.Sprintf("spend:bench:%s:%s:%s", namespace, agentID, at.UTC().Format("2006-01-02"))
}

// CheckAndSpend atomically admits or rejects a spend against the agent's cap.
func (l *Limiter) CheckAndSpend(ctx context.Context, agentID uuid.UUID, amountCents, capCents int64) (allowed bool, spentCents int64, err error) {
	if amountCents < 0 {
		return false, 0, fmt.Errorf("spendcap: negative amount %d", amountCents)
	}

	res, err := checkAndSpend.Run(ctx, l.rdb, []string{keyFor(agentID, time.Now())}, amountCents, capCents).Result()
	if err != nil {
		return false, 0, fmt.Errorf("spendcap: run script: %w", err)
	}

	pair, ok := res.([]any)
	if !ok || len(pair) != 2 {
		return false, 0, fmt.Errorf("spendcap: unexpected script result %#v", res)
	}
	verdict, ok1 := pair[0].(int64)
	total, ok2 := pair[1].(int64)
	if !ok1 || !ok2 {
		return false, 0, fmt.Errorf("spendcap: unexpected script result types %#v", res)
	}

	return verdict == 1, total, nil
}

// CheckAndSpendNamespaced is CheckAndSpend against an isolated counter.
func (l *Limiter) CheckAndSpendNamespaced(ctx context.Context, namespace string, agentID uuid.UUID, amountCents, capCents int64) (allowed bool, spentCents int64, err error) {
	if amountCents < 0 {
		return false, 0, fmt.Errorf("spendcap: negative amount %d", amountCents)
	}
	if namespace == "" {
		return false, 0, fmt.Errorf("spendcap: namespace is required")
	}

	res, err := checkAndSpend.Run(ctx, l.rdb,
		[]string{keyForNamespaced(namespace, agentID, time.Now())}, amountCents, capCents).Result()
	if err != nil {
		return false, 0, fmt.Errorf("spendcap: run script: %w", err)
	}

	pair, ok := res.([]any)
	if !ok || len(pair) != 2 {
		return false, 0, fmt.Errorf("spendcap: unexpected script result %#v", res)
	}
	verdict, ok1 := pair[0].(int64)
	total, ok2 := pair[1].(int64)
	if !ok1 || !ok2 {
		return false, 0, fmt.Errorf("spendcap: unexpected script result types %#v", res)
	}

	return verdict == 1, total, nil
}

// Spent reports how much an agent has spent in the current window without
// committing anything. A missing key means the agent has not spent today, which
// is zero rather than an error.
func (l *Limiter) Spent(ctx context.Context, agentID uuid.UUID) (int64, error) {
	spent, err := l.rdb.Get(ctx, keyFor(agentID, time.Now())).Int64()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("spendcap: read spend: %w", err)
	}
	return spent, nil
}
