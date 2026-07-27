import { useMutation, useQueryClient } from '@tanstack/react-query'
import { setAgentPolicy, type AgentPolicyScope } from '../api/guardrail'
import { queryKeys } from './queryKeys'

/** Replaces one agent's scope and cap. A PUT replaces the whole policy. */
export function useUpdateAgentPolicy() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, scope }: { id: string; scope: AgentPolicyScope }) => setAgentPolicy(id, scope),
    onSuccess: (_data, { id }) => {
      queryClient.invalidateQueries({ queryKey: queryKeys.agents })
      // The cap changed, so the gauge's remaining figure is stale too.
      queryClient.invalidateQueries({ queryKey: queryKeys.agentSpend(id) })
    },
  })
}
