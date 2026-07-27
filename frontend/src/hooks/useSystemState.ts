import { useQuery } from '@tanstack/react-query'
import { getSystemState } from '../api/guardrail'
import { LIVE_REFETCH_MS, queryKeys } from './queryKeys'

/** The fleet-wide kill switch. Polled so the control never shows a stale state. */
export function useSystemState() {
  return useQuery({
    queryKey: queryKeys.systemState,
    queryFn: getSystemState,
    refetchInterval: LIVE_REFETCH_MS,
  })
}
