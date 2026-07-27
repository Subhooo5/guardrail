package policy_test

import (
	"context"
	"strings"
	"testing"

	"guardrail/backend/internal/policy"
)

func newEngine(t *testing.T) *policy.Engine {
	t.Helper()
	e, err := policy.New(context.Background())
	if err != nil {
		t.Fatalf("compile policy: %v", err)
	}
	return e
}

// broad is a scope that permits the "transfer"/"payments" pair used below.
var broad = &policy.AgentPolicy{
	AllowedActions:    []string{"transfer", "read_balance"},
	AllowedCategories: []string{"payments", "reporting"},
}

func TestEvaluate(t *testing.T) {
	engine := newEngine(t)

	tests := []struct {
		name         string
		req          policy.Request
		scope        *policy.AgentPolicy
		wantAllow    bool
		wantInReason string
	}{
		{
			name:         "allows when action and category are both in scope",
			req:          policy.Request{Action: "transfer", Category: "payments"},
			scope:        broad,
			wantAllow:    true,
			wantInReason: "within the agent's allowed scope",
		},
		{
			name:         "denies naming the action when only the action is out of scope",
			req:          policy.Request{Action: "delete_account", Category: "payments"},
			scope:        broad,
			wantAllow:    false,
			wantInReason: `action "delete_account" is not in the agent's allowed actions`,
		},
		{
			name:         "denies naming the category when only the category is out of scope",
			req:          policy.Request{Action: "transfer", Category: "trading"},
			scope:        broad,
			wantAllow:    false,
			wantInReason: `category "trading" is not in the agent's allowed categories`,
		},
		{
			name:         "denies naming both when neither is in scope",
			req:          policy.Request{Action: "delete_account", Category: "trading"},
			scope:        broad,
			wantAllow:    false,
			wantInReason: "both outside the agent's allowed scope",
		},
		{
			name:         "denies an agent with an empty allow-list",
			req:          policy.Request{Action: "transfer", Category: "payments"},
			scope:        &policy.AgentPolicy{},
			wantAllow:    false,
			wantInReason: "both outside the agent's allowed scope",
		},
		{
			name:         "denies an agent with no policy row at all",
			req:          policy.Request{Action: "transfer", Category: "payments"},
			scope:        nil,
			wantAllow:    false,
			wantInReason: "both outside the agent's allowed scope",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			allow, reason, err := engine.Evaluate(context.Background(), tc.req, tc.scope)
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if allow != tc.wantAllow {
				t.Errorf("allow = %v, want %v (reason: %s)", allow, tc.wantAllow, reason)
			}
			if !strings.Contains(reason, tc.wantInReason) {
				t.Errorf("reason = %q, want it to contain %q", reason, tc.wantInReason)
			}
		})
	}
}

// One agent's scope must never leak into another's. This is the property that
// the `with data.agent_policy` injection has to guarantee under concurrency,
// since a single prepared query serves every agent in the fleet.
func TestEvaluateIsolatesScopesUnderConcurrency(t *testing.T) {
	engine := newEngine(t)

	narrow := &policy.AgentPolicy{
		AllowedActions:    []string{"read_balance"},
		AllowedCategories: []string{"reporting"},
	}

	const iterations = 200
	errs := make(chan error, iterations*2)
	done := make(chan struct{})

	check := func(req policy.Request, scope *policy.AgentPolicy, want bool) {
		allow, _, err := engine.Evaluate(context.Background(), req, scope)
		if err != nil {
			errs <- err
			return
		}
		if allow != want {
			errs <- errConcurrency{want: want, got: allow}
		}
	}

	go func() {
		defer close(done)
		for range iterations {
			check(policy.Request{Action: "transfer", Category: "payments"}, broad, true)
		}
	}()
	for range iterations {
		check(policy.Request{Action: "transfer", Category: "payments"}, narrow, false)
	}
	<-done
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent evaluation: %v", err)
	}
}

type errConcurrency struct {
	want, got bool
}

func (e errConcurrency) Error() string {
	return "decision leaked across agents: got allow=" +
		map[bool]string{true: "true", false: "false"}[e.got] + ", want allow=" +
		map[bool]string{true: "true", false: "false"}[e.want]
}
