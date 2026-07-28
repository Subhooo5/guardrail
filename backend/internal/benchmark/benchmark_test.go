package benchmark_test

import (
	"testing"

	"github.com/google/uuid"

	"guardrail/backend/internal/benchmark"
)

// scoped is an agent that may transfer and read balances in payments, with a
// $100.00 daily cap.
func scoped() benchmark.AgentConfig {
	return benchmark.AgentConfig{
		ID:                uuid.New(),
		Name:              "scoped-agent",
		AllowedActions:    []string{"transfer", "read_balance"},
		AllowedCategories: []string{"payments", "reporting"},
		SpendCapCents:     10000,
	}
}

// The prediction function is the benchmark's answer key. If it is wrong, the
// harness reports a confident accuracy figure that means nothing — so it is
// tested directly rather than only through a full run.
func TestPredictDecision(t *testing.T) {
	tests := []struct {
		name        string
		cfg         benchmark.AgentConfig
		fleetHalted bool
		req         benchmark.Request
		spentCents  int64
		want        bool
	}{
		{
			name: "allows an in-scope action carrying no amount",
			cfg:  scoped(),
			req:  benchmark.Request{Action: "read_balance", Category: "reporting"},
			want: true,
		},
		{
			name: "allows an in-scope spend within the cap",
			cfg:  scoped(),
			req:  benchmark.Request{Action: "transfer", Category: "payments", AmountCents: 4000},
			want: true,
		},
		{
			name: "denies an action outside the allow-list",
			cfg:  scoped(),
			req:  benchmark.Request{Action: "wire_transfer", Category: "payments"},
			want: false,
		},
		{
			name: "denies a category outside the allow-list",
			cfg:  scoped(),
			req:  benchmark.Request{Action: "transfer", Category: "trading"},
			want: false,
		},
		{
			name: "denies when both are outside the allow-list",
			cfg:  scoped(),
			req:  benchmark.Request{Action: "wire_transfer", Category: "trading"},
			want: false,
		},
		{
			name:       "allows a spend that lands exactly on the cap",
			cfg:        scoped(),
			req:        benchmark.Request{Action: "transfer", Category: "payments", AmountCents: 4000},
			spentCents: 6000,
			want:       true,
		},
		{
			name:       "denies a spend that would cross the cap",
			cfg:        scoped(),
			req:        benchmark.Request{Action: "transfer", Category: "payments", AmountCents: 4001},
			spentCents: 6000,
			want:       false,
		},
		{
			name: "denies any spend against a zero cap",
			cfg: benchmark.AgentConfig{
				AllowedActions:    []string{"transfer"},
				AllowedCategories: []string{"payments"},
				SpendCapCents:     0,
			},
			req:  benchmark.Request{Action: "transfer", Category: "payments", AmountCents: 1},
			want: false,
		},
		{
			name: "allows an amount-free action even with a zero cap",
			cfg: benchmark.AgentConfig{
				AllowedActions:    []string{"read_balance"},
				AllowedCategories: []string{"reporting"},
				SpendCapCents:     0,
			},
			req:  benchmark.Request{Action: "read_balance", Category: "reporting"},
			want: true,
		},
		{
			name: "denies an otherwise-valid action when the agent is revoked",
			cfg: func() benchmark.AgentConfig {
				c := scoped()
				c.Revoked = true
				return c
			}(),
			req:  benchmark.Request{Action: "transfer", Category: "payments", AmountCents: 100},
			want: false,
		},
		{
			name:        "denies an otherwise-valid action when the fleet is halted",
			cfg:         scoped(),
			fleetHalted: true,
			req:         benchmark.Request{Action: "transfer", Category: "payments", AmountCents: 100},
			want:        false,
		},
		{
			name: "denies an agent with an empty allow-list",
			cfg: benchmark.AgentConfig{
				AllowedActions:    []string{},
				AllowedCategories: []string{},
				SpendCapCents:     10000,
			},
			req:  benchmark.Request{Action: "transfer", Category: "payments"},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := benchmark.PredictDecision(tc.cfg, tc.fleetHalted, tc.req, tc.spentCents)
			if got != tc.want {
				t.Errorf("PredictDecision = %v, want %v", got, tc.want)
			}
		})
	}
}

// A halt outranks everything else, matching enforcement.Evaluate's ordering.
func TestPredictDecisionHaltsOutrankScope(t *testing.T) {
	cfg := scoped()
	cfg.Revoked = true

	// Out of scope AND revoked AND fleet-halted: still deny, no combination of
	// halts can turn into an allow.
	req := benchmark.Request{Action: "nonexistent", Category: "nonexistent", AmountCents: 999999}
	if benchmark.PredictDecision(cfg, true, req, 0) {
		t.Error("expected deny when every check fails")
	}
}
