import { useQuery } from '@tanstack/react-query'
import { listAuditLog } from '../api/guardrail'
import { LIVE_REFETCH_MS, queryKeys } from './queryKeys'

/** Recent decisions, newest first, in the order the API returns them. */
export function useAuditLog(limit = 100) {
  return useQuery({
    queryKey: queryKeys.auditLog(limit),
    queryFn: () => listAuditLog(limit),
    refetchInterval: LIVE_REFETCH_MS,
  })
}
