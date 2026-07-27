// Package audit records every authorization decision as a tamper-evident,
// hash-chained log that backs the dashboard's audit view (task 4 support).
//
// The chain is global rather than per-agent: a single ordered record of every
// decision Guardrail has made, so a missing or altered entry is detectable no
// matter which agent it concerned.
package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// chainLockKey serialises audit appends across every connection in the pool.
//
// Appending to the chain is a read-then-write (read the
// newest hash, write a row committing to it). Two concurrent evaluations that
// both read hash N would both write rows claiming N as their predecessor,
// forking the chain and silently destroying the tamper-evidence the log exists
// to provide. That is precisely the check-then-act race Guardrail is built to
// stop agents from committing — its own audit trail cannot be guilty of it.
const chainLockKey int64 = 0x6775617264726169 // "guardrai"

// Decision is the outcome recorded for an action. The audit_log table constrains
// the column to exactly these two values.
type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionDeny  Decision = "deny"
)

// SpendContext is the budget state surrounding a decision that carried money.
// It is nil for actions with no amount, which is most of them.
type SpendContext struct {
	AmountCents int64 `json:"amount_cents"`
	CapCents    int64 `json:"spend_cap_cents"`
	// SpentAfterCents is the day's total once the attempt resolved. It is nil
	// when the spend check never ran — a permission denial short-circuits
	// before Redis is touched, so there is no total to report and "unknown" is
	// a different fact from "zero".
	SpentAfterCents *int64 `json:"spent_after_cents"`
}

// Entry is one immutable record in the audit chain. PrevHash links each entry
// to its predecessor so any retroactive edit breaks the chain.
type Entry struct {
	ID uuid.UUID `json:"id"`
	// AgentID is nil for fleet-wide operator actions, which concern the whole
	// system rather than any one agent.
	AgentID   *uuid.UUID `json:"agent_id"`
	Action    string     `json:"action"`
	Category  string     `json:"category"`
	Decision  Decision   `json:"decision"`
	Reason    string     `json:"reason"`
	PrevHash  string     `json:"prev_hash"`
	Hash      string     `json:"hash"`
	CreatedAt time.Time  `json:"created_at"`
	// Spend is nil when the action carried no amount.
	Spend *SpendContext `json:"spend,omitempty"`
}

// Log appends to and reads the audit chain.
type Log struct {
	db *pgxpool.Pool
}

// New returns a Log backed by the given pool.
func New(db *pgxpool.Pool) *Log {
	return &Log{db: db}
}

// absentValue marks an optional field that has no value. It is distinct from
// every valid int64 rendering — those are digits, optionally led by '-' — so
// "absent", "zero" and "negative" can never produce the same pre-image.
const absentValue = "-"

// encodeOptional renders a nullable money field for hashing.
func encodeOptional(v *int64) string {
	if v == nil {
		return absentValue
	}
	return strconv.FormatInt(*v, 10)
}

// encodeOptionalUUID renders a nullable agent reference for hashing.
//
// A present agent encodes exactly as it always has, so entries written before
// fleet-wide events existed still recompute to the same hash.
func encodeOptionalUUID(v *uuid.UUID) string {
	if v == nil {
		return absentValue
	}
	return v.String()
}

// ComputeHash derives an entry's hash from its predecessor and its contents.
//
// It covers all ten recorded fields, including the nullable agent reference and
// the three optional spend values. Those are nullable in the table, so anything
// the hash does not cover could be rewritten after the fact without breaking
// the chain — an audit log that records a value it does not commit to is only
// partly tamper-evident.
//
// Fields are joined with a separator that cannot appear in a UUID, a decision,
// an RFC3339 timestamp or a decimal integer, so no two distinct entries can
// produce the same pre-image by shifting content across a field boundary.
func ComputeHash(
	prevHash string,
	agentID *uuid.UUID,
	action, category string,
	decision Decision,
	reason string,
	at time.Time,
	amountCents, spendCapCents, spentAfterCents *int64,
) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		prevHash,
		encodeOptionalUUID(agentID),
		action,
		category,
		string(decision),
		reason,
		at.UTC().Format(time.RFC3339Nano),
		encodeOptional(amountCents),
		encodeOptional(spendCapCents),
		encodeOptional(spentAfterCents),
	}, "\x1f")))
	return hex.EncodeToString(sum[:])
}

// hashFields returns the three optional spend values in the form ComputeHash
// expects: all nil when the action carried no money.
func (s *SpendContext) hashFields() (amountCents, spendCapCents, spentAfterCents *int64) {
	if s == nil {
		return nil, nil, nil
	}
	return &s.AmountCents, &s.CapCents, s.SpentAfterCents
}

// Append writes one decision to the chain and returns the stored entry.
//
// The timestamp is generated here rather than by the database, because it is
// part of the hash pre-image and the value hashed must be exactly the value
// stored. spend is nil for actions that carried no amount, and agentID is nil
// for fleet-wide operator actions that concern no single agent.
func (l *Log) Append(ctx context.Context, agentID *uuid.UUID, action, category string, decision Decision, reason string, spend *SpendContext) (Entry, error) {
	tx, err := l.db.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("audit: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Held until commit or rollback; every other appender queues behind it.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, chainLockKey); err != nil {
		return Entry{}, fmt.Errorf("audit: acquire chain lock: %w", err)
	}

	var prevHash string
	err = tx.QueryRow(ctx,
		`SELECT hash FROM audit_log ORDER BY created_at DESC, id DESC LIMIT 1`,
	).Scan(&prevHash)
	if err != nil && err != pgx.ErrNoRows {
		return Entry{}, fmt.Errorf("audit: read chain head: %w", err)
	}
	// pgx.ErrNoRows leaves prevHash empty, which is the genesis entry's anchor.

	entry := Entry{
		ID:        uuid.New(),
		AgentID:   agentID,
		Action:    action,
		Category:  category,
		Decision:  decision,
		Reason:    reason,
		PrevHash:  prevHash,
		CreatedAt: time.Now().UTC(),
		Spend:     spend,
	}
	amountCents, capCents, spentAfterCents := spend.hashFields()
	entry.Hash = ComputeHash(entry.PrevHash, entry.AgentID, entry.Action, entry.Category, entry.Decision, entry.Reason, entry.CreatedAt,
		amountCents, capCents, spentAfterCents)

	_, err = tx.Exec(ctx,
		`INSERT INTO audit_log (id, agent_id, action, category, decision, reason, prev_hash, hash, created_at,
		                        amount_cents, spend_cap_cents, spent_after_cents)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		entry.ID, entry.AgentID, entry.Action, entry.Category, string(entry.Decision), entry.Reason, entry.PrevHash, entry.Hash, entry.CreatedAt,
		amountCents, capCents, spentAfterCents,
	)
	if err != nil {
		return Entry{}, fmt.Errorf("audit: insert: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Entry{}, fmt.Errorf("audit: commit: %w", err)
	}
	return entry, nil
}

// List returns the most recent entries, newest first.
func (l *Log) List(ctx context.Context, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}

	rows, err := l.db.Query(ctx,
		`SELECT id, agent_id, action, category, decision, reason, coalesce(prev_hash, ''), hash, created_at,
		        amount_cents, spend_cap_cents, spent_after_cents
		   FROM audit_log
		  ORDER BY created_at DESC, id DESC
		  LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("audit: list: %w", err)
	}
	defer rows.Close()

	entries := []Entry{}
	for rows.Next() {
		var (
			e                                      Entry
			amountCents, capCents, spentAfterCents *int64
		)
		if err := rows.Scan(&e.ID, &e.AgentID, &e.Action, &e.Category, &e.Decision, &e.Reason, &e.PrevHash, &e.Hash, &e.CreatedAt,
			&amountCents, &capCents, &spentAfterCents); err != nil {
			return nil, fmt.Errorf("audit: scan: %w", err)
		}
		// amount_cents is the marker: it is written whenever the action carried
		// money, whether or not the spend check went on to run. Reconstructing
		// Spend faithfully matters beyond display — Verify rehashes these three
		// values, so a lossy read would report a false tamper.
		if amountCents != nil {
			e.Spend = &SpendContext{AmountCents: *amountCents, SpentAfterCents: spentAfterCents}
			if capCents != nil {
				e.Spend.CapCents = *capCents
			}
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// Verify walks a slice of entries ordered oldest-first and reports the first
// break in the chain, if any. Exposed so the chain can be checked from a test
// or by hand against GET /v1/audit-log.
func Verify(oldestFirst []Entry) error {
	prev := ""
	for i, e := range oldestFirst {
		if e.PrevHash != prev {
			return fmt.Errorf("audit: entry %s (index %s) claims prev_hash %q, expected %q",
				e.ID, strconv.Itoa(i), e.PrevHash, prev)
		}
		amountCents, capCents, spentAfterCents := e.Spend.hashFields()
		want := ComputeHash(e.PrevHash, e.AgentID, e.Action, e.Category, e.Decision, e.Reason, e.CreatedAt,
			amountCents, capCents, spentAfterCents)
		if want != e.Hash {
			return fmt.Errorf("audit: entry %s has hash %q, recomputed %q — contents were altered", e.ID, e.Hash, want)
		}
		prev = e.Hash
	}
	return nil
}
