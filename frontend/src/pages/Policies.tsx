import { Plus, SlidersHorizontal } from 'lucide-react'
import { useState } from 'react'
import type { Agent } from '../api/guardrail'
import { AddAgentDialog } from '../components/agents/AddAgentDialog'
import { AgentCard } from '../components/agents/AgentCard'
import { AgentPolicyForm } from '../components/agents/AgentPolicyForm'
import { Button } from '../components/ui/Button'
import { SearchInput } from '../components/ui/SearchInput'
import { useAgents } from '../hooks/useAgents'
import { useAgentSearch } from '../hooks/useAgentSearch'

export function Policies() {
  const [adding, setAdding] = useState(false)
  const [editingId, setEditingId] = useState<string | null>(null)

  const agents = useAgents()
  const { query, setQuery, results } = useAgentSearch(agents.data)

  return (
    <div className="mx-auto max-w-6xl px-6 py-16">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-border pb-6">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Policies</h1>
          <p className="mt-2 text-sm text-muted">
            Define and edit the permission scopes each agent runs under.
          </p>
        </div>
        <div className="flex items-center gap-3">
          <SearchInput value={query} onChange={setQuery} className="w-56" />
          <Button variant="primary" onClick={() => setAdding(true)}>
            <Plus size={15} strokeWidth={2} />
            Add agent
          </Button>
        </div>
      </div>

      {agents.isLoading && <p className="py-16 text-sm text-muted">Loading agents…</p>}

      {agents.isError && (
        <p className="mt-8 rounded-lg border border-deny/30 bg-deny/5 px-4 py-3 text-sm text-deny">
          {(agents.error as Error).message}
        </p>
      )}

      {agents.data?.length === 0 && (
        <div className="mt-8 rounded-lg border border-dashed border-border-strong px-6 py-16 text-center">
          <h2 className="text-sm font-medium tracking-tight">No agents yet</h2>
          <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-muted">
            Guardrail has nothing to govern until an agent is registered. Create one, then grant it
            the actions, categories and budget it needs.
          </p>
          <div className="mt-6 flex justify-center">
            <Button variant="primary" onClick={() => setAdding(true)}>
              <Plus size={15} strokeWidth={2} />
              Add your first agent
            </Button>
          </div>
        </div>
      )}

      {agents.data && agents.data.length > 0 && results.length === 0 && (
        <p className="mt-8 rounded-lg border border-dashed border-border-strong px-6 py-12 text-center text-sm text-muted">
          No agent matches <span className="font-mono">{query}</span>.
        </p>
      )}

      {results.length > 0 && (
        <div className="mt-8 space-y-4">
          {results.map((agent: Agent) => (
            <AgentCard key={agent.id} agent={agent}>
              {editingId === agent.id ? (
                <AgentPolicyForm agent={agent} onDone={() => setEditingId(null)} />
              ) : (
                <div className="mt-4 flex justify-end border-t border-border pt-4">
                  <Button variant="secondary" onClick={() => setEditingId(agent.id)}>
                    <SlidersHorizontal size={14} strokeWidth={1.75} />
                    Edit policy
                  </Button>
                </div>
              )}
            </AgentCard>
          ))}
        </div>
      )}

      <AddAgentDialog open={adding} onClose={() => setAdding(false)} />
    </div>
  )
}
