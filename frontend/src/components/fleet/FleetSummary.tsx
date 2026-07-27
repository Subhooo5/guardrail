import type { Agent } from '../../api/guardrail'
import { centsToDisplay } from '../../lib/money'

type FleetSummaryProps = {
  agents: Agent[]
}

/**
 * Fleet counts, derived from the agents list rather than a dedicated endpoint —
 * the data is already loaded, and a second source could disagree with the cards
 * rendered directly below it.
 */
export function FleetSummary({ agents }: FleetSummaryProps) {
  const revoked = agents.filter((a) => a.revoked_at !== null).length
  const totalCapCents = agents.reduce((sum, a) => sum + a.spend_cap_cents, 0)

  const stats = [
    { label: 'Agents', value: String(agents.length) },
    { label: 'Active', value: String(agents.length - revoked) },
    { label: 'Revoked', value: String(revoked) },
    { label: 'Combined daily cap', value: centsToDisplay(totalCapCents) },
  ]

  return (
    <dl className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-border bg-border sm:grid-cols-4">
      {stats.map(({ label, value }) => (
        <div key={label} className="bg-surface px-5 py-4">
          <dt className="text-xs text-muted">{label}</dt>
          <dd className="mt-1 font-mono text-xl tracking-tight">{value}</dd>
        </div>
      ))}
    </dl>
  )
}
