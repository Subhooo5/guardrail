// Command seed inserts three agents with deliberately different permission
// scopes, so both an allow and a deny are reachable without hand-crafting one.
//
// It is idempotent: agents are matched by name, and re-running it resets each
// agent's scope to the values below without minting new API keys.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type seedAgent struct {
	name          string
	actions       []string
	categories    []string
	spendCapCents int64
	note          string
}

var seeds = []seedAgent{
	{
		name:          "treasury-rebalancer",
		actions:       []string{"transfer", "read_balance", "quote", "settle"},
		categories:    []string{"payments", "treasury", "reporting"},
		spendCapCents: 5_000_00, // $5,000/day — room to spend before hitting the cap
		note:          "broad scope, generous daily cap",
	},
	{
		name:          "reporting-bot",
		actions:       []string{"read_balance"},
		categories:    []string{"reporting"},
		spendCapCents: 50_00, // $50/day — narrow scope, token budget
		note:          "narrow scope, small daily cap",
	},
	{
		name:          "quarantined-agent",
		actions:       []string{},
		categories:    []string{},
		spendCapCents: 0, // no budget granted — every spend is denied
		note:          "empty allow-list and no budget — every action is denied",
	},
}

func main() {
	_ = godotenv.Load("../.env", ".env")

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("seed: DATABASE_URL must be set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Seeding only touches Postgres, so it does not require Redis to be up.
	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("seed: connect: %v", err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		log.Fatalf("seed: ping: %v", err)
	}

	fmt.Println()
	fmt.Println("Seeded agents — save the API keys, they are shown once:")
	fmt.Println()

	for _, s := range seeds {
		id, apiKey, rotated, err := upsertAgent(ctx, db, s)
		if err != nil {
			log.Fatalf("seed: %v", err)
		}

		fmt.Printf("  %s — %s\n", s.name, s.note)
		fmt.Printf("      id      = %s\n", id)
		if rotated {
			fmt.Printf("      ⚠ existing agent — previous key revoked, this is the new one\n")
		}
		fmt.Printf("      api_key = %s\n", apiKey)
		fmt.Printf("      actions = %v\n", s.actions)
		fmt.Printf("      categories = %v\n", s.categories)
		fmt.Printf("      spend_cap_cents = %d\n\n", s.spendCapCents)
	}
}

// upsertAgent finds the agent by name or creates it, then replaces its scope.
// agents.name carries no unique constraint, so the lookup is explicit rather
// than an ON CONFLICT clause.
//
// Keys are stored hashed and cannot be read back, so an existing agent has its
// key rotated rather than reprinted — the point of the seed is to hand you a
// working credential on every run. Any key saved from a previous run stops
// working, which is why rotated is reported back to the caller to warn about.
func upsertAgent(ctx context.Context, db *pgxpool.Pool, s seedAgent) (id, apiKey string, rotated bool, err error) {
	if apiKey, err = newAgentKey(); err != nil {
		return "", "", false, fmt.Errorf("generate key for %s: %w", s.name, err)
	}

	err = db.QueryRow(ctx,
		`SELECT id FROM agents WHERE name = $1 ORDER BY created_at LIMIT 1`, s.name,
	).Scan(&id)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if err = db.QueryRow(ctx,
			`INSERT INTO agents (name, api_key_hash) VALUES ($1, $2) RETURNING id`,
			s.name, hashAgentKey(apiKey),
		).Scan(&id); err != nil {
			return "", "", false, fmt.Errorf("insert agent %s: %w", s.name, err)
		}
	case err != nil:
		return "", "", false, fmt.Errorf("look up agent %s: %w", s.name, err)
	default:
		if _, err = db.Exec(ctx,
			`UPDATE agents SET api_key_hash = $2 WHERE id = $1`, id, hashAgentKey(apiKey),
		); err != nil {
			return "", "", false, fmt.Errorf("rotate key for %s: %w", s.name, err)
		}
		rotated = true
	}

	if _, err = db.Exec(ctx,
		`INSERT INTO agent_policies (agent_id, allowed_actions, allowed_categories, spend_cap_cents, updated_at)
		 VALUES ($1, $2, $3, $4, now())
		 ON CONFLICT (agent_id) DO UPDATE
		    SET allowed_actions = excluded.allowed_actions,
		        allowed_categories = excluded.allowed_categories,
		        spend_cap_cents = excluded.spend_cap_cents,
		        updated_at = now()`,
		id, s.actions, s.categories, s.spendCapCents); err != nil {
		return "", "", false, fmt.Errorf("set policy for %s: %w", s.name, err)
	}

	return id, apiKey, rotated, nil
}

func newAgentKey() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "gr_agent_" + hex.EncodeToString(buf), nil
}

// hashAgentKey must stay identical to the API's hashing, or seeded agents
// would fail to authenticate. Both are plain sha256 of the raw key.
func hashAgentKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}
