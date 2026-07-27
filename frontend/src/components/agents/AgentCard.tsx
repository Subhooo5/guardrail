import { useState, type ReactNode } from 'react'
import type { Agent } from '../../api/guardrail'
import { useAgentSpend } from '../../hooks/useAgentSpend'
import { Button } from '../ui/Button'
import { StatusBadge } from '../ui/StatusBadge'
import { SpendGauge } from './SpendGauge'

type AgentCardProps = {
  agent: Agent
  /** True when the fleet-wide emergency stop is in force. */
  fleetHalted?: boolean
  /** Live spend polling is only worth it on the fleet dashboard. */
  showSpend?: boolean
  onRevoke?: (agent: Agent) => void
  onUnrevoke?: (agent: Agent) => void
  /** Extra content — the policy editor on the Policies page. */
  children?: ReactNode
  footer?: ReactNode
}

function Chips({ label, values }: { label: string; values: string[] }) {
  return (
    <div>
      <p className="text-xs text-muted">{label}</p>
      <div className="mt-1.5 flex flex-wrap gap-1">
        {values.length === 0 ? (
          <span className="font-mono text-xs text-muted">none — everything denied</span>
        ) : (
          values.map((value) => (
            <span key={value} className="rounded bg-surface-raised px-2 py-0.5 font-mono text-xs">
              {value}
            </span>
          ))
        )}
      </div>
    </div>
  )
}

export function AgentCard({
  agent,
  fleetHalted = false,
  showSpend = false,
  onRevoke,
  onUnrevoke,
  children,
  footer,
}: AgentCardProps) {
  const [showId, setShowId] = useState(false)
  const revoked = agent.revoked_at !== null

  // Only the fleet dashboard polls spend; the Policies page has no use for it.
  const spend = useAgentSpend(agent.id, showSpend)

  // A revoked agent is stopped for its own reason; a halted one is caught in a
  // fleet-wide stop. The border says which at a glance, before any text is read.
  const borderClass = revoked
    ? 'border-halt/50'
    : fleetHalted
      ? 'border-halt/25 border-dashed'
      : 'border-border'

  return (
    <div
      className={`rounded-lg border bg-surface p-5 transition-colors duration-200 ${borderClass}`}
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="text-sm font-medium tracking-tight">{agent.name}</h3>
            <StatusBadge status={revoked ? 'revoked' : fleetHalted ? 'halted' : 'active'} />
          </div>

          <button
            type="button"
            onClick={() => setShowId((v) => !v)}
            title={agent.id}
            className="mt-1 block font-mono text-[11px] text-muted transition-colors duration-200 hover:text-foreground"
          >
            {showId ? agent.id : `${agent.id.slice(0, 8)}…`}
          </button>
        </div>

        {(onRevoke || onUnrevoke) && (
          <div className="flex gap-2">
            {revoked
              ? onUnrevoke && (
                  <Button variant="secondary" onClick={() => onUnrevoke(agent)}>
                    Restore
                  </Button>
                )
              : onRevoke && (
                  <Button variant="danger" onClick={() => onRevoke(agent)}>
                    Revoke
                  </Button>
                )}
          </div>
        )}
      </div>

      {revoked && (
        <p className="mt-3 rounded-md border border-halt/30 bg-halt/5 px-3 py-2 text-xs text-halt">
          Revoked
          {agent.revoked_reason ? `: ${agent.revoked_reason}` : ''}
          {agent.revoked_at && (
            <span className="ml-1 font-mono opacity-80">
              ({new Date(agent.revoked_at).toLocaleString()})
            </span>
          )}
        </p>
      )}

      {!revoked && fleetHalted && (
        <p className="mt-3 rounded-md border border-halt/20 border-dashed px-3 py-2 text-xs text-muted">
          This agent is permitted, but the fleet-wide emergency stop is halting every request.
        </p>
      )}

      <div className="mt-4 grid gap-4 sm:grid-cols-2">
        <Chips label="Allowed actions" values={agent.allowed_actions} />
        <Chips label="Allowed categories" values={agent.allowed_categories} />
      </div>

      <div className="mt-4 border-t border-border pt-4">
        <SpendGauge
          spentCents={spend.data?.spent_cents ?? 0}
          capCents={spend.data?.cap_cents ?? agent.spend_cap_cents}
          loading={showSpend && spend.isLoading}
        />
      </div>

      {children}
      {footer}
    </div>
  )
}
