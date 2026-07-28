import { useMutation, useQueryClient } from '@tanstack/react-query'
import { runBenchmark } from '../api/guardrail'
import { queryKeys } from './queryKeys'

/**
 * Triggers a benchmark run. The request is synchronous and takes as long as the
 * run does, so callers should show a pending state rather than assume it is
 * instant.
 */
export function useRunBenchmark() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (params: { agent_ids?: string[]; actions_per_agent?: number }) =>
      runBenchmark(params),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.benchmarks })
    },
  })
}
