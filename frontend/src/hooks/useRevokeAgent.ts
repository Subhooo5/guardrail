import { useMutation, useQueryClient } from '@tanstack/react-query'
import { revokeAgent } from '../api/guardrail'
import { queryKeys } from './queryKeys'

/** Halts one agent. Also refreshes the audit log, which records the action. */
export function useRevokeAgent() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) => revokeAgent(id, reason),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.agents })
      queryClient.invalidateQueries({ queryKey: ['audit-log'] })
    },
  })
}
