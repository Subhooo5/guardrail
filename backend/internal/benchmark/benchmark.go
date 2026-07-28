// Package benchmark measures Guardrail's enforcement accuracy and the latency
// it adds to an agent action (task 5).
//
// It runs in-process against the same components the real evaluate path uses —
// the compiled Rego engine, each agent's actual stored policy, real revocation
// and emergency-stop state — so the numbers describe the deployed system rather
// than a model of it.
//
// Two things it deliberately does not touch:
//
//   - The audit log. A benchmark run is a self-test, not agent activity, and an
//     audit trail padded with synthetic decisions stops being an audit trail.
//   - Real spend counters. Spend runs through an isolated Redis namespace, so a
//     run never consumes an agent's actual daily budget.
package benchmark

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"guardrail/backend/internal/policy"
	"guardrail/backend/internal/spendcap"
)

// DefaultActionsPerAgent is used when the caller does not specify one.
const DefaultActionsPerAgent = 200

// MaxActionsPerAgent keeps a UI-triggered run finishing in seconds. Runs are
// synchronous by design — there is no job queue in this project.
const MaxActionsPerAgent = 2000

// AgentConfig is one agent's real, current configuration as the harness sees it.
type AgentConfig struct {
	ID                uuid.UUID
	Name              string
	AllowedActions    []string
	AllowedCategories []string
	SpendCapCents     int64
	Revoked           bool
}

// Request is one synthetic action put to the enforcement components.
type Request struct {
	Action      string
	Category    string
	AmountCents int64
}

// PredictDecision computes what Guardrail *should* answer, independently of what
// it actually answers.
//
// This is the harness's answer key, and it is derived from the agent's real
// configuration rather than hardcoded. It mirrors the ordering in
// enforcement.Evaluate exactly — fleet stop, then revocation, then the
// permission rule the Rego module encodes, then the spend cap. If this drifts
// from that ordering the benchmark reports confident nonsense, which is why it
// is the one part of this package with direct tests.
//
// spentCents is the total already committed in this run's isolated window,
// before this request.
func PredictDecision(cfg AgentConfig, fleetHalted bool, req Request, spentCents int64) bool {
	if fleetHalted || cfg.Revoked {
		return false
	}

	// The Rego rule: allowed only if BOTH the action and the category appear in
	// the agent's allow-lists.
	if !slices.Contains(cfg.AllowedActions, req.Action) {
		return false
	}
	if !slices.Contains(cfg.AllowedCategories, req.Category) {
		return false
	}

	// Actions carrying no amount never reach the spend check.
	if req.AmountCents == 0 {
		return true
	}
	// Matches the Lua script: rejected when the new total would cross the cap,
	// so landing exactly on the cap is still within budget.
	return spentCents+req.AmountCents <= cfg.SpendCapCents
}

// AgentResult is one agent's contribution to a run.
type AgentResult struct {
	AgentID     uuid.UUID `json:"agent_id"`
	AgentName   string    `json:"agent_name"`
	Actions     int       `json:"actions"`
	AccuracyPct float64   `json:"accuracy_pct"`
}

// Summary is the outcome of one run.
type Summary struct {
	ID               uuid.UUID     `json:"id"`
	StartedAt        time.Time     `json:"started_at"`
	CompletedAt      time.Time     `json:"completed_at"`
	AgentCount       int           `json:"agent_count"`
	ActionsRun       int           `json:"actions_run"`
	CorrectDecisions int           `json:"correct_decisions"`
	AccuracyPct      float64       `json:"accuracy_pct"`
	LatencyP50Ms     float64       `json:"latency_p50_ms"`
	LatencyP95Ms     float64       `json:"latency_p95_ms"`
	LatencyP99Ms     float64       `json:"latency_p99_ms"`
	PerAgent         []AgentResult `json:"per_agent_breakdown"`
}

// Runner executes benchmark runs.
type Runner struct {
	db      *pgxpool.Pool
	engine  *policy.Engine
	limiter *spendcap.Limiter
}

// New builds a Runner over the same engine and limiter the server already uses.
func New(db *pgxpool.Pool, engine *policy.Engine, limiter *spendcap.Limiter) *Runner {
	return &Runner{db: db, engine: engine, limiter: limiter}
}

// Run benchmarks the given agents, or every non-revoked agent when none are
// named, and records the result.
func (r *Runner) Run(ctx context.Context, agentIDs []uuid.UUID, actionsPerAgent int) (Summary, error) {
	if actionsPerAgent <= 0 {
		actionsPerAgent = DefaultActionsPerAgent
	}
	if actionsPerAgent > MaxActionsPerAgent {
		actionsPerAgent = MaxActionsPerAgent
	}

	startedAt := time.Now().UTC()

	fleetHalted, err := r.emergencyStopActive(ctx)
	if err != nil {
		return Summary{}, err
	}

	configs, err := r.loadAgentConfigs(ctx, agentIDs)
	if err != nil {
		return Summary{}, err
	}
	if len(configs) == 0 {
		return Summary{}, fmt.Errorf("benchmark: no agents to benchmark")
	}

	// One namespace per run keeps this run's spend counters away from both the
	// real ones and any previous run's.
	namespace := uuid.NewString()

	var (
		durations  []time.Duration
		totalCount int
		correct    int
		perAgent   []AgentResult
	)

	for _, cfg := range configs {
		requests := generateRequests(cfg, actionsPerAgent)

		// Mirrors the isolated counter so predictions stay independent of what
		// the limiter reports back.
		var predictedSpent int64
		agentCorrect := 0

		for _, req := range requests {
			expected := PredictDecision(cfg, fleetHalted, req, predictedSpent)

			started := time.Now()
			actual, err := r.evaluate(ctx, namespace, cfg, fleetHalted, req)
			durations = append(durations, time.Since(started))
			if err != nil {
				return Summary{}, err
			}

			if expected == actual {
				agentCorrect++
			}
			if expected && req.AmountCents != 0 {
				predictedSpent += req.AmountCents
			}
			totalCount++
		}

		correct += agentCorrect
		perAgent = append(perAgent, AgentResult{
			AgentID:     cfg.ID,
			AgentName:   cfg.Name,
			Actions:     len(requests),
			AccuracyPct: percent(agentCorrect, len(requests)),
		})
	}

	summary := Summary{
		StartedAt:        startedAt,
		CompletedAt:      time.Now().UTC(),
		AgentCount:       len(configs),
		ActionsRun:       totalCount,
		CorrectDecisions: correct,
		AccuracyPct:      percent(correct, totalCount),
		LatencyP50Ms:     percentileMs(durations, 50),
		LatencyP95Ms:     percentileMs(durations, 95),
		LatencyP99Ms:     percentileMs(durations, 99),
		PerAgent:         perAgent,
	}

	if err := r.persist(ctx, &summary); err != nil {
		return Summary{}, err
	}
	return summary, nil
}

// evaluate puts one request through the real enforcement components, in the same
// order enforcement.Evaluate uses. It writes no audit entry.
func (r *Runner) evaluate(ctx context.Context, namespace string, cfg AgentConfig, fleetHalted bool, req Request) (bool, error) {
	// The halt path short-circuits before Rego or Redis, exactly as it does in
	// production — timing it here is what makes the halted case comparable.
	if fleetHalted || cfg.Revoked {
		return false, nil
	}

	allow, _, err := r.engine.Evaluate(ctx, policy.Request{
		Action:      req.Action,
		Category:    req.Category,
		AmountCents: req.AmountCents,
	}, &policy.AgentPolicy{
		AllowedActions:    cfg.AllowedActions,
		AllowedCategories: cfg.AllowedCategories,
	})
	if err != nil {
		return false, err
	}
	if !allow || req.AmountCents == 0 {
		return allow, nil
	}

	withinCap, _, err := r.limiter.CheckAndSpendNamespaced(ctx, namespace, cfg.ID, req.AmountCents, cfg.SpendCapCents)
	if err != nil {
		return false, err
	}
	return withinCap, nil
}

// generateRequests builds a per-agent mix of requests that should be allowed and
// requests that should be denied.
//
// The in-scope cases are sampled from the agent's own configured strings — the
// harness has no vocabulary of its own and assumes nothing about what domain the
// agents operate in. The out-of-scope cases use generated strings that cannot
// collide with a real one.
func generateRequests(cfg AgentConfig, count int) []Request {
	requests := make([]Request, 0, count)
	hasScope := len(cfg.AllowedActions) > 0 && len(cfg.AllowedCategories) > 0

	// Sized so a handful of spends crosses the cap, exercising and timing the
	// rejection path rather than only the happy one.
	spendAmount := int64(0)
	if cfg.SpendCapCents > 0 {
		spendAmount = cfg.SpendCapCents/3 + 1
	}

	for i := range count {
		switch {
		// Two in five requests are deliberately outside the agent's scope.
		case i%5 == 3 || !hasScope:
			requests = append(requests, Request{
				Action:      syntheticValue("action", i),
				Category:    pickOr(cfg.AllowedCategories, i, syntheticValue("category", i)),
				AmountCents: 0,
			})
		case i%5 == 4:
			requests = append(requests, Request{
				Action:      pickOr(cfg.AllowedActions, i, syntheticValue("action", i)),
				Category:    syntheticValue("category", i),
				AmountCents: 0,
			})
		default:
			requests = append(requests, Request{
				Action:      cfg.AllowedActions[i%len(cfg.AllowedActions)],
				Category:    cfg.AllowedCategories[i%len(cfg.AllowedCategories)],
				AmountCents: spendAmount,
			})
		}
	}
	return requests
}

// syntheticValue produces a string that cannot appear in a real allow-list.
func syntheticValue(kind string, i int) string {
	return fmt.Sprintf("gr_bench_absent_%s_%d", kind, i)
}

func pickOr(values []string, i int, fallback string) string {
	if len(values) == 0 {
		return fallback
	}
	return values[i%len(values)]
}

func percent(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}

// percentileMs returns the nearest-rank percentile of the durations, in
// milliseconds. The data is small enough that sorting is cheaper than anything
// clever.
func percentileMs(durations []time.Duration, p int) float64 {
	if len(durations) == 0 {
		return 0
	}
	sorted := slices.Clone(durations)
	slices.Sort(sorted)

	// Nearest-rank: ceil(p/100 * n), converted to a 0-based index.
	rank := (p*len(sorted) + 99) / 100
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return float64(sorted[rank-1].Microseconds()) / 1000
}

// emergencyStopActive reads the fleet kill switch, so a run made while the fleet
// is halted measures the halted path rather than reporting a false failure.
func (r *Runner) emergencyStopActive(ctx context.Context) (bool, error) {
	var active bool
	if err := r.db.QueryRow(ctx,
		`SELECT emergency_stop_active FROM system_state WHERE id = true`).Scan(&active); err != nil {
		return false, fmt.Errorf("postgres: read system state: %w", err)
	}
	return active, nil
}

// loadAgentConfigs reads the agents' real configuration. Read-only, and the same
// columns the enforcement path reads.
func (r *Runner) loadAgentConfigs(ctx context.Context, agentIDs []uuid.UUID) ([]AgentConfig, error) {
	const base = `SELECT a.id, a.name,
	                     coalesce(p.allowed_actions, '{}'),
	                     coalesce(p.allowed_categories, '{}'),
	                     coalesce(p.spend_cap_cents, 0),
	                     a.revoked_at IS NOT NULL
	                FROM agents a
	                LEFT JOIN agent_policies p ON p.agent_id = a.id `

	// With no agents named, benchmark the live fleet: a revoked agent's only
	// possible outcome is deny, which measures nothing interesting.
	query := base + `WHERE a.revoked_at IS NULL ORDER BY a.created_at`
	args := []any{}
	if len(agentIDs) > 0 {
		query = base + `WHERE a.id = ANY($1) ORDER BY a.created_at`
		args = append(args, agentIDs)
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: load benchmark agents: %w", err)
	}
	defer rows.Close()

	configs := []AgentConfig{}
	for rows.Next() {
		var cfg AgentConfig
		if err := rows.Scan(&cfg.ID, &cfg.Name, &cfg.AllowedActions, &cfg.AllowedCategories,
			&cfg.SpendCapCents, &cfg.Revoked); err != nil {
			return nil, fmt.Errorf("postgres: scan benchmark agent: %w", err)
		}
		configs = append(configs, cfg)
	}
	return configs, rows.Err()
}

// persist records the run and fills in its generated id.
func (r *Runner) persist(ctx context.Context, s *Summary) error {
	breakdown, err := json.Marshal(s.PerAgent)
	if err != nil {
		return fmt.Errorf("benchmark: encode breakdown: %w", err)
	}

	err = r.db.QueryRow(ctx,
		`INSERT INTO benchmark_runs
		   (started_at, completed_at, agent_count, actions_run, correct_decisions,
		    accuracy_pct, latency_p50_ms, latency_p95_ms, latency_p99_ms, per_agent_breakdown)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING id`,
		s.StartedAt, s.CompletedAt, s.AgentCount, s.ActionsRun, s.CorrectDecisions,
		s.AccuracyPct, s.LatencyP50Ms, s.LatencyP95Ms, s.LatencyP99Ms, breakdown,
	).Scan(&s.ID)
	if err != nil {
		return fmt.Errorf("postgres: save benchmark run: %w", err)
	}
	return nil
}

// List returns past runs, most recent first.
func (r *Runner) List(ctx context.Context, limit int) ([]Summary, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}

	rows, err := r.db.Query(ctx,
		`SELECT id, started_at, completed_at, agent_count, actions_run, correct_decisions,
		        accuracy_pct, latency_p50_ms, latency_p95_ms, latency_p99_ms, per_agent_breakdown
		   FROM benchmark_runs
		  ORDER BY started_at DESC
		  LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: list benchmark runs: %w", err)
	}
	defer rows.Close()

	runs := []Summary{}
	for rows.Next() {
		var (
			s           Summary
			completedAt *time.Time
			breakdown   []byte
		)
		if err := rows.Scan(&s.ID, &s.StartedAt, &completedAt, &s.AgentCount, &s.ActionsRun,
			&s.CorrectDecisions, &s.AccuracyPct, &s.LatencyP50Ms, &s.LatencyP95Ms, &s.LatencyP99Ms,
			&breakdown); err != nil {
			return nil, fmt.Errorf("postgres: scan benchmark run: %w", err)
		}
		if completedAt != nil {
			s.CompletedAt = *completedAt
		}
		if err := json.Unmarshal(breakdown, &s.PerAgent); err != nil {
			return nil, fmt.Errorf("benchmark: decode breakdown: %w", err)
		}
		runs = append(runs, s)
	}
	return runs, rows.Err()
}
