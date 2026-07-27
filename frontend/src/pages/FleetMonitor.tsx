import { useState } from 'react'
import type { Agent } from '../api/guardrail'
import { AgentCard } from '../components/agents/AgentCard'
import { EmergencyStopControl } from '../components/fleet/EmergencyStopControl'
import { FleetSummary } from '../components/fleet/FleetSummary'
import { ConfirmDialog } from '../components/ui/ConfirmDialog'
import { SearchInput } from '../components/ui/SearchInput'
import { useAgents } from '../hooks/useAgents'
import { useAgentSearch } from '../hooks/useAgentSearch'
import { useRevokeAgent } from '../hooks/useRevokeAgent'
import { useSystemState } from '../hooks/useSystemState'
import { useUnrevokeAgent } from '../hooks/useUnrevokeAgent'

type PendingAction = { agent: Agent; kind: 'revoke' | 'unrevoke' }

/**
 * The operator dashboard: fleet state, the kill switch, and live per-agent
 * spend. Everything here polls, so a change made elsewhere shows up without a
 * manual refresh.
 */
export function FleetMonitor() {
  const [pending, setPending] = useState<PendingAction | null>(null)

  const agents = useAgents()
  const { query, setQuery, results } = useAgentSearch(agents.data)
  const systemState = useSystemState()
  const revokeAgent = useRevokeAgent()
  const unrevokeAgent = useUnrevokeAgent()

  const fleetHalted = systemState.data?.emergency_stop_active ?? false
  const mutating = revokeAgent.isPending || unrevokeAgent.isPending
  const error = (revokeAgent.error ?? unrevokeAgent.error) as Error | null

  async function handleConfirm(reason: string) {
    if (!pending) return
    const args = { id: pending.agent.id, reason }
    if (pending.kind === 'revoke') await revokeAgent.mutateAsync(args)
    else await unrevokeAgent.mutateAsync(args)
    setPending(null)
  }

  return (
    <div className="mx-auto max-w-6xl px-6 py-16">
      <div className="border-b border-border pb-6">
        <h1 className="text-2xl font-semibold tracking-tight">Fleet</h1>
        <p className="mt-2 text-sm text-muted">
          Live activity across every deployed agent, and the controls to stop it.
        </p>
      </div>

      {agents.data && (
        <div className="mt-8">
          <FleetSummary agents={agents.data} />
        </div>
      )}

      {agents.data && agents.data.length > 0 && (
        <div className="mt-4 flex justify-end">
          <SearchInput value={query} onChange={setQuery} className="w-full sm:w-72" />
        </div>
      )}

      <div className="mt-4">
        <EmergencyStopControl />
      </div>

      {agents.isLoading && <p className="py-16 text-sm text-muted">Loading fleet…</p>}

      {agents.isError && (
        <p className="mt-8 rounded-lg border border-deny/30 bg-deny/5 px-4 py-3 text-sm text-deny">
          {(agents.error as Error).message}
        </p>
      )}

      {agents.data?.length === 0 && (
        <div className="mt-8 rounded-lg border border-dashed border-border-strong px-6 py-16 text-center">
          <h2 className="text-sm font-medium tracking-tight">No agents deployed</h2>
          <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-muted">
            Register an agent on the Policies page and it will appear here with its live spend and
            revocation controls.
          </p>
        </div>
      )}

      {agents.data && agents.data.length > 0 && results.length === 0 && (
        <p className="mt-8 rounded-lg border border-dashed border-border-strong px-6 py-12 text-center text-sm text-muted">
          No agent matches <span className="font-mono">{query}</span>.
        </p>
      )}

      {results.length > 0 && (
        <div className="mt-8 grid gap-4 lg:grid-cols-2">
          {results.map((agent: Agent) => (
            <AgentCard
              key={agent.id}
              agent={agent}
              fleetHalted={fleetHalted}
              showSpend
              onRevoke={(a) => setPending({ agent: a, kind: 'revoke' })}
              onUnrevoke={(a) => setPending({ agent: a, kind: 'unrevoke' })}
            />
          ))}
        </div>
      )}

      <ConfirmDialog
        open={pending?.kind === 'revoke'}
        title={`Revoke ${pending?.agent.name ?? ''}?`}
        description="This agent's requests will be denied immediately, before any permission or budget check runs. Its policy and budget are left intact, so restoring it returns it to exactly this configuration."
        confirmLabel="Revoke agent"
        confirmVariant="danger"
        pending={mutating}
        error={error?.message ?? null}
        onConfirm={handleConfirm}
        onCancel={() => setPending(null)}
      />

      <ConfirmDialog
        open={pending?.kind === 'unrevoke'}
        title={`Restore ${pending?.agent.name ?? ''}?`}
        description="The agent returns to its configured permissions and spend cap."
        confirmLabel="Restore agent"
        confirmVariant="primary"
        reasonRequired={false}
        pending={mutating}
        error={error?.message ?? null}
        onConfirm={handleConfirm}
        onCancel={() => setPending(null)}
      />
    </div>
  )
}
