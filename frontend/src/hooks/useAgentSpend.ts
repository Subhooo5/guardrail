import { useQuery } from '@tanstack/react-query'
import { getAgentSpend } from '../api/guardrail'
import { LIVE_REFETCH_MS, queryKeys } from './queryKeys'

/**
 * One agent's cap, spend so far today, and remaining budget.
 *
 * `enabled` lets a caller that only renders a static cap skip the poll — the
 * Policies page has no reason to fetch every agent's live spend.
 */
export function useAgentSpend(agentId: string, enabled = true) {
  return useQuery({
    queryKey: queryKeys.agentSpend(agentId),
    queryFn: () => getAgentSpend(agentId),
    refetchInterval: LIVE_REFETCH_MS,
    enabled: enabled && agentId !== '',
  })
}
