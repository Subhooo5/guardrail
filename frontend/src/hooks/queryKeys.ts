/**
 * Query keys, shared so mutations invalidate exactly what they affect.
 * Not a hook — kept beside them because nothing else references these.
 */
export const queryKeys = {
  agents: ['agents'] as const,
  agentSpend: (agentId: string) => ['agent-spend', agentId] as const,
  systemState: ['system-state'] as const,
  auditLog: (limit: number) => ['audit-log', limit] as const,
  benchmarks: ['benchmarks'] as const,
}

/**
 * Poll interval for the live dashboard views. Enforcement state changes on the
 * backend without the UI acting, so the operator's view has to converge on its
 * own — a stale kill-switch reading is the one thing this page cannot show.
 */
export const LIVE_REFETCH_MS = 2500
