import { useMutation, useQueryClient } from '@tanstack/react-query'
import { unrevokeAgent } from '../api/guardrail'
import { queryKeys } from './queryKeys'

/** Restores one agent. */
export function useUnrevokeAgent() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) => unrevokeAgent(id, reason),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.agents })
      queryClient.invalidateQueries({ queryKey: ['audit-log'] })
    },
  })
}
