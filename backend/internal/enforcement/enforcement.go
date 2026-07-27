// Package enforcement ties the permission model, the agent's stored scope and
// the audit log into a single decision path.
//
// Every agent action funnels through Evaluator.Evaluate. Tasks 2 and 3 add
// their checks to the ordered sequence in that method — see the comment there
// for where they slot in and why the order matters.
package enforcement

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"guardrail/backend/internal/audit"
	"guardrail/backend/internal/policy"
	"guardrail/backend/internal/spendcap"
)

// ErrAgentNotFound is returned when the request names an agent that does not exist.
var ErrAgentNotFound = errors.New("enforcement: agent not found")

// Result is the outcome returned to the calling agent and written to the audit log.
type Result struct {
	Decision audit.Decision `json:"decision"`
	Reason   string         `json:"reason"`
	EntryID  uuid.UUID      `json:"audit_entry_id"`
}

// Evaluator is the single decision path for agent actions.
type Evaluator struct {
	db      *pgxpool.Pool
	engine  *policy.Engine
	log     *audit.Log
	limiter *spendcap.Limiter
}

// New builds an Evaluator.
func New(db *pgxpool.Pool, engine *policy.Engine, log *audit.Log, limiter *spendcap.Limiter) *Evaluator {
	return &Evaluator{db: db, engine: engine, log: log, limiter: limiter}
}

// Evaluate decides whether an agent may take an action, and records the result.
//
// The checks run in a fixed order, and every path — allow or deny — ends in an
// audit write. A decision Guardrail made but did not record would be worse than
// no decision at all.
//
// Order of checks:
//  1. Revocation / emergency stop (task 3) — ahead of everything. A halted
//     agent's request is not evaluated on its merits at all.
//  2. Permission model (task 1) — is this action in the agent's scope?
//  3. Spend caps (task 2) — only reached if the permission model allowed.
//
// Each check produces the same (allow, reason) pair shape so the audit entry
// and the dashboard stay uniform regardless of which check denied.
func (e *Evaluator) Evaluate(ctx context.Context, agentID uuid.UUID, req policy.Request) (Result, error) {
	state, err := e.loadAgentState(ctx, agentID)
	if err != nil {
		return Result{}, err
	}

	stopped, err := e.emergencyStopActive(ctx)
	if err != nil {
		return Result{}, err
	}

	// Spend context is recorded for any action carrying money, even one that
	// was rejected before the spend check ran — an operator reviewing a denial
	// wants to see what was being attempted.
	var spend *audit.SpendContext
	if req.AmountCents != 0 {
		spend = &audit.SpendContext{AmountCents: req.AmountCents, CapCents: state.capCents}
	}

	// A halt is the cheapest path through Evaluate by design: it reaches a
	// decision without compiling a Rego query or making a Redis round-trip.
	// When the fleet is being stopped, the enforcement layer is the last thing
	// that should be doing extra work. The fleet-wide stop is reported ahead of
	// the per-agent one, since it is the broader fact an operator needs first.
	if halted, reason := haltReason(stopped, state); halted {
		return e.record(ctx, agentID, req, audit.DecisionDeny, reason, spend)
	}

	allow, reason, err := e.engine.Evaluate(ctx, req, state.scope)
	if err != nil {
		return Result{}, err
	}

	// Only spend budget on an action that is otherwise permitted. Checking a
	// denied action would consume budget for something that never happens, and
	// an action with no amount has nothing to check — skipping it also spares
	// the Redis round-trip on the read-only majority of traffic.
	if allow && req.AmountCents != 0 {
		withinCap, spentAfter, err := e.limiter.CheckAndSpend(ctx, agentID, req.AmountCents, spend.CapCents)
		if err != nil {
			return Result{}, err
		}
		spend.SpentAfterCents = &spentAfter

		if !withinCap {
			// A runtime numeric fact, not a policy rule, so the explanation is
			// built here rather than in Rego.
			allow = false
			reason = fmt.Sprintf("spend cap exceeded: attempted %d, %d remaining of %d cap",
				req.AmountCents, spend.CapCents-spentAfter, spend.CapCents)
		}
	}

	decision := audit.DecisionDeny
	if allow {
		decision = audit.DecisionAllow
	}

	return e.record(ctx, agentID, req, decision, reason, spend)
}

// haltReason reports whether the agent is stopped, and why.
//
// The fleet-wide stop takes precedence: if both are in force, an operator
// reading the audit log needs to see the broader cause first.
func haltReason(stopped bool, state agentState) (bool, string) {
	switch {
	case stopped:
		return true, "fleet emergency stop active"
	case state.revoked && state.revokedReason != "":
		return true, "agent revoked: " + state.revokedReason
	case state.revoked:
		return true, "agent revoked"
	default:
		return false, ""
	}
}

// record writes the decision to the audit log and shapes the result. Every path
// through Evaluate ends here: a decision Guardrail made but did not record would
// be worse than no decision at all.
func (e *Evaluator) record(ctx context.Context, agentID uuid.UUID, req policy.Request, decision audit.Decision, reason string, spend *audit.SpendContext) (Result, error) {
	entry, err := e.log.Append(ctx, &agentID, req.Action, req.Category, decision, reason, spend)
	if err != nil {
		// The decision is not returned if it could not be recorded: an
		// unlogged allow is an action nobody can account for afterwards.
		return Result{}, err
	}
	return Result{Decision: decision, Reason: reason, EntryID: entry.ID}, nil
}

// emergencyStopActive reads the fleet-wide kill switch.
//
// system_state is a singleton by construction (boolean primary key with
// CHECK (id)), so this is always a single-row read with no ambiguity about
// which row is authoritative.
func (e *Evaluator) emergencyStopActive(ctx context.Context) (bool, error) {
	var active bool
	err := e.db.QueryRow(ctx, `SELECT emergency_stop_active FROM system_state WHERE id = true`).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		// The migration seeds the row. If it is missing the fleet's halt state
		// is unknown, and guessing "not halted" would be the unsafe guess.
		return false, errors.New("enforcement: system_state row is missing")
	}
	if err != nil {
		return false, fmt.Errorf("postgres: read system state: %w", err)
	}
	return active, nil
}

// agentState is everything Evaluate needs about one agent, read in a single
// query. It is grouped into a struct rather than returned as loose values
// because the caller needs four unrelated facts and positional returns stop
// being readable well before that.
type agentState struct {
	// scope is nil when the agent has no policy row — never scoped, so
	// default-deny applies.
	scope         *policy.AgentPolicy
	capCents      int64
	revoked       bool
	revokedReason string
}

// loadAgentState reads the agent's permission scope, daily spend cap and
// revocation status.
//
// The cap and revocation status are kept off policy.AgentPolicy deliberately:
// that struct is the document handed to Rego, and neither a budget nor a kill
// switch is a policy rule.
//
// A missing agent is an error, but an agent with no policy row is not: it has
// simply never been scoped, and default-deny plus a zero cap handle it.
func (e *Evaluator) loadAgentState(ctx context.Context, agentID uuid.UUID) (agentState, error) {
	var (
		state         agentState
		found         bool
		scope         policy.AgentPolicy
		revokedReason *string
	)

	err := e.db.QueryRow(ctx,
		`SELECT p.agent_id IS NOT NULL,
		        coalesce(p.allowed_actions, '{}'),
		        coalesce(p.allowed_categories, '{}'),
		        coalesce(p.spend_cap_cents, 0),
		        a.revoked_at IS NOT NULL,
		        a.revoked_reason
		   FROM agents a
		   LEFT JOIN agent_policies p ON p.agent_id = a.id
		  WHERE a.id = $1`, agentID,
	).Scan(&found, &scope.AllowedActions, &scope.AllowedCategories, &state.capCents, &state.revoked, &revokedReason)

	if errors.Is(err, pgx.ErrNoRows) {
		return agentState{}, ErrAgentNotFound
	}
	if err != nil {
		return agentState{}, fmt.Errorf("postgres: load agent state: %w", err)
	}

	if found {
		state.scope = &scope
	}
	if revokedReason != nil {
		state.revokedReason = *revokedReason
	}
	return state, nil
}
