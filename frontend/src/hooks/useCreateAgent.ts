import { useMutation, useQueryClient } from '@tanstack/react-query'
import { createAgent } from '../api/guardrail'
import { queryKeys } from './queryKeys'

/** Creates an agent. The returned api_key is shown once and never again. */
export function useCreateAgent() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (name: string) => createAgent(name),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.agents })
    },
  })
}
