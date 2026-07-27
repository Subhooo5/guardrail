# Guardrail permission model (task 1).
#
# This policy is generic: it contains no per-agent logic and no hardcoded agent
# names. The calling agent's scope arrives as data.agent_policy, injected by the
# backend at evaluation time from that agent's agent_policies row.
#
# An action is permitted only if BOTH its action and its category appear in the
# agent's allow-lists. Default deny: anything not explicitly permitted is denied,
# including a request for an agent with no policy row at all.

package guardrail.permission

import rego.v1

default allow := false

allow if {
	action_allowed
	category_allowed
}

action_allowed if {
	input.action in data.agent_policy.allowed_actions
}

category_allowed if {
	input.category in data.agent_policy.allowed_categories
}

# reason explains the outcome in operator-readable language. The four cases are
# mutually exclusive, so exactly one ever holds — the audit log and the dashboard
# need to show *why* a decision was reached, not just allow/deny.

reason := sprintf("action %q in category %q is within the agent's allowed scope", [input.action, input.category]) if {
	action_allowed
	category_allowed
}

reason := sprintf("action %q is not in the agent's allowed actions", [input.action]) if {
	not action_allowed
	category_allowed
}

reason := sprintf("category %q is not in the agent's allowed categories", [input.category]) if {
	action_allowed
	not category_allowed
}

reason := sprintf("action %q and category %q are both outside the agent's allowed scope", [input.action, input.category]) if {
	not action_allowed
	not category_allowed
}
