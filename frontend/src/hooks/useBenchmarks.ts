import { useQuery } from '@tanstack/react-query'
import { listBenchmarks } from '../api/guardrail'
import { queryKeys } from './queryKeys'

/**
 * Past benchmark runs. Deliberately not polled — results change only when an
 * operator triggers a run, and the mutation invalidates this query itself.
 */
export function useBenchmarks() {
  return useQuery({
    queryKey: queryKeys.benchmarks,
    queryFn: listBenchmarks,
  })
}
