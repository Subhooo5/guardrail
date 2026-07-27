// Package policy evaluates an agent's requested action against the operator's
// permission model, using Rego policies embedded via OPA (task 1).
//
// The policy source is generic; the calling agent's scope is supplied per
// evaluation. Nothing here touches the database — callers load the agent's
// policy row and hand it in.
package policy

import (
	"context"
	"errors"
	"fmt"

	"github.com/open-policy-agent/opa/rego"

	"guardrail/backend/policies"
)

// policyFile is the embedded Rego module backing the permission model.
const policyFile = "permission.rego"

// query asks for the whole permission document (allow + reason) in one pass.
//
// The `with` modifier is what lets a single prepared query serve every agent:
// the module reads data.agent_policy, and we rebind that document to a value
// carried on the input for the duration of each evaluation. The alternative —
// writing the agent's scope into an OPA store before each eval — would take a
// store write lock and serialise every agent action behind it. Guardrail sits
// in the hot path of real agent activity, so evaluation has to stay concurrent.
const query = "data.guardrail.permission with data.agent_policy as input.agent_policy"

// Request is a single action an agent is asking permission to take.
//
// Money is integer cents throughout. Spend caps are enforced against these
// values, and a float amount compared to a cents-based cap would make the
// boundary approximate — the one thing an enforcement boundary cannot be.
type Request struct {
	Action      string `json:"action"`
	Category    string `json:"category"`
	ResourceID  string `json:"resource_id,omitempty"`
	AmountCents int64  `json:"amount_cents,omitempty"`
}

// AgentPolicy is one agent's configured scope, as stored in agent_policies.
type AgentPolicy struct {
	AllowedActions    []string `json:"allowed_actions"`
	AllowedCategories []string `json:"allowed_categories"`
}

// Decision is the result of evaluating a single request.
type Decision struct {
	Allow  bool
	Reason string
}

// Engine holds the compiled Rego query used to authorize agent actions.
// It is safe for concurrent use and is built once at startup.
type Engine struct {
	query rego.PreparedEvalQuery
}

// New compiles the embedded permission policy.
func New(ctx context.Context) (*Engine, error) {
	src, err := policies.FS.ReadFile(policyFile)
	if err != nil {
		return nil, fmt.Errorf("policy: read embedded policy: %w", err)
	}

	prepared, err := rego.New(
		rego.Query(query),
		rego.Module(policyFile, string(src)),
	).PrepareForEval(ctx)
	if err != nil {
		return nil, fmt.Errorf("policy: compile: %w", err)
	}

	return &Engine{query: prepared}, nil
}

// Evaluate runs the permission policy for one request under one agent's scope.
//
// A nil agentPolicy is not an error: an agent with no configured scope has an
// empty allow-list, and default-deny does the rest.
func (e *Engine) Evaluate(ctx context.Context, req Request, agentPolicy *AgentPolicy) (bool, string, error) {
	scope := AgentPolicy{AllowedActions: []string{}, AllowedCategories: []string{}}
	if agentPolicy != nil {
		if agentPolicy.AllowedActions != nil {
			scope.AllowedActions = agentPolicy.AllowedActions
		}
		if agentPolicy.AllowedCategories != nil {
			scope.AllowedCategories = agentPolicy.AllowedCategories
		}
	}

	input := map[string]any{
		"action":   req.Action,
		"category": req.Category,
		"agent_policy": map[string]any{
			"allowed_actions":    scope.AllowedActions,
			"allowed_categories": scope.AllowedCategories,
		},
	}
	if req.ResourceID != "" {
		input["resource_id"] = req.ResourceID
	}
	if req.AmountCents != 0 {
		input["amount_cents"] = req.AmountCents
	}

	results, err := e.query.Eval(ctx, rego.EvalInput(input))
	if err != nil {
		return false, "", fmt.Errorf("policy: eval: %w", err)
	}
	if len(results) == 0 || len(results[0].Expressions) == 0 {
		return false, "", errors.New("policy: evaluation produced no result")
	}

	doc, ok := results[0].Expressions[0].Value.(map[string]any)
	if !ok {
		return false, "", fmt.Errorf("policy: unexpected result shape %T", results[0].Expressions[0].Value)
	}

	allow, _ := doc["allow"].(bool)
	reason, _ := doc["reason"].(string)
	if reason == "" {
		// The policy always defines a reason; treat a missing one as a bug in
		// the module rather than silently logging an empty explanation.
		return false, "", errors.New("policy: module returned no reason")
	}

	return allow, reason, nil
}
