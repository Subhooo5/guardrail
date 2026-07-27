import { useQuery } from '@tanstack/react-query'
import { listAgents } from '../api/guardrail'
import { LIVE_REFETCH_MS, queryKeys } from './queryKeys'

/** Every agent with its current scope and revocation status. */
export function useAgents() {
  return useQuery({
    queryKey: queryKeys.agents,
    queryFn: listAgents,
    refetchInterval: LIVE_REFETCH_MS,
  })
}
