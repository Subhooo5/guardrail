import { useMutation, useQueryClient } from '@tanstack/react-query'
import { clearEmergencyStop } from '../api/guardrail'
import { queryKeys } from './queryKeys'

/** Clears the fleet-wide emergency stop. */
export function useResumeFleet() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (reason: string) => clearEmergencyStop(reason),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.systemState })
      queryClient.invalidateQueries({ queryKey: ['audit-log'] })
    },
  })
}
