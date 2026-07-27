import { useMutation, useQueryClient } from '@tanstack/react-query'
import { activateEmergencyStop } from '../api/guardrail'
import { queryKeys } from './queryKeys'

/** Halts the entire fleet. */
export function useEmergencyStop() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (reason: string) => activateEmergencyStop(reason),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.systemState })
      queryClient.invalidateQueries({ queryKey: ['audit-log'] })
    },
  })
}
