type Status = 'active' | 'revoked' | 'halted'

type StatusBadgeProps = {
  status: Status
}

/**
 * Agent lifecycle state.
 *
 * `halted` means the fleet-wide emergency stop is in force — the agent itself is
 * fine. `revoked` means this specific agent was stopped. Keeping them visually
 * distinct is the point: an operator has to tell at a glance whether one agent
 * is in trouble or everything is.
 *
 * Amber (`halt`) rather than red for both stopped states, per DESIGN.md: red is
 * reserved for a denied decision, not a configuration state.
 */
const styles: Record<Status, string> = {
  active: 'border-border-strong text-muted',
  revoked: 'border-halt/40 text-halt bg-halt/10',
  halted: 'border-halt/40 text-halt bg-halt/10',
}

const labels: Record<Status, string> = {
  active: 'Active',
  revoked: 'Revoked',
  halted: 'Fleet halted',
}

export function StatusBadge({ status }: StatusBadgeProps) {
  return (
    <span
      className={`inline-flex items-center rounded-full border px-2 py-0.5 font-mono text-[11px] tracking-wide ${styles[status]}`}
    >
      {labels[status]}
    </span>
  )
}
