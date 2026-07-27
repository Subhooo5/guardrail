/**
 * Typed bindings for the Guardrail control-plane API.
 *
 * Shapes here mirror backend/internal/api exactly. Operator authentication is
 * handled inside the client — nothing in this file constructs a header.
 *
 * Money is integer cents throughout. Never send a float: spend caps are
 * enforced against these values.
 */

import { api } from './client'

export type AgentPolicyScope = {
  allowed_actions: string[]
  allowed_categories: string[]
  /** Daily budget. 0 means no budget granted, not unlimited. */
  spend_cap_cents: number
}

export type Agent = AgentPolicyScope & {
  id: string
  name: string
  created_at: string
  /** Non-null when the agent is individually revoked. */
  revoked_at: string | null
  revoked_reason: string | null
  /** Returned only by createAgent — the key is shown once, at creation. */
  api_key?: string
}

export type Decision = 'allow' | 'deny'

/** Budget state for a decision that carried money; absent otherwise. */
export type SpendContext = {
  amount_cents: number
  spend_cap_cents: number
  /** null when the request was rejected before the spend check ran. */
  spent_after_cents: number | null
}

export type AuditEntry = {
  id: string
  /** null for fleet-wide operator events, which concern no single agent. */
  agent_id: string | null
  action: string
  category: string
  decision: Decision
  reason: string
  prev_hash: string
  hash: string
  created_at: string
  spend?: SpendContext
}

export type AgentSpend = {
  cap_cents: number
  spent_cents: number
  remaining_cents: number
}

export type SystemState = {
  emergency_stop_active: boolean
  activated_at: string | null
  activated_reason: string | null
}

export type RevocationResult = {
  id: string
  name: string
  revoked: boolean
  revoked_at: string | null
  revoked_reason: string | null
  audit_entry_id: string
}

export type EvaluateRequest = {
  action: string
  category: string
  resource_id?: string
  amount_cents?: number
}

export type EvaluateResult = {
  decision: Decision
  reason: string
  audit_entry_id: string
}

/* ---------------------------------------------------------------- agents -- */

/** POST /v1/agents — creates an agent and returns its one-time API key. */
export function createAgent(name: string) {
  return api.post<Agent>('/v1/agents', { name })
}

/** GET /v1/agents — every agent with its current scope and revocation status. */
export function listAgents() {
  return api.get<{ agents: Agent[] }>('/v1/agents').then((r) => r.agents)
}

/** GET /v1/agents/:id — a single agent. */
export function getAgent(id: string) {
  return api.get<Agent>(`/v1/agents/${id}`)
}

/** PUT /v1/agents/:id/policy — replaces the agent's scope and cap wholesale. */
export function setAgentPolicy(id: string, scope: AgentPolicyScope) {
  return api.put<Agent>(`/v1/agents/${id}/policy`, scope)
}

/** GET /v1/agents/:id/spend — cap, spend so far today, and what is left. */
export function getAgentSpend(id: string) {
  return api.get<AgentSpend>(`/v1/agents/${id}/spend`)
}

/* ------------------------------------------------------------ revocation -- */

/** POST /v1/agents/:id/revoke — halts one agent. Idempotent. */
export function revokeAgent(id: string, reason: string) {
  return api.post<RevocationResult>(`/v1/agents/${id}/revoke`, { reason })
}

/** POST /v1/agents/:id/unrevoke — restores one agent. Idempotent. */
export function unrevokeAgent(id: string, reason: string) {
  return api.post<RevocationResult>(`/v1/agents/${id}/unrevoke`, { reason })
}

/* -------------------------------------------------------- emergency stop -- */

/** POST /v1/emergency-stop — halts the entire fleet. */
export function activateEmergencyStop(reason: string) {
  return api.post<SystemState>('/v1/emergency-stop', { reason })
}

/** POST /v1/emergency-stop/clear — resumes the fleet. */
export function clearEmergencyStop(reason: string) {
  return api.post<SystemState>('/v1/emergency-stop/clear', { reason })
}

/** GET /v1/system-state — current fleet kill-switch state. Read-only. */
export function getSystemState() {
  return api.get<SystemState>('/v1/system-state')
}

/* ------------------------------------------------------------- audit log -- */

/** GET /v1/audit-log — recent decisions, newest first. */
export function listAuditLog(limit = 100) {
  return api.get<{ entries: AuditEntry[] }>(`/v1/audit-log?limit=${limit}`).then((r) => r.entries)
}

/* ----------------------------------------------------------- agent plane -- */

/**
 * POST /v1/actions/evaluate — an agent asking permission to act.
 *
 * This is the agent plane, not the operator plane: it authenticates with that
 * agent's own API key, so the key is an explicit argument.
 */
export function evaluateAction(agentApiKey: string, req: EvaluateRequest) {
  return api.post<EvaluateResult>('/v1/actions/evaluate', req, agentApiKey)
}
