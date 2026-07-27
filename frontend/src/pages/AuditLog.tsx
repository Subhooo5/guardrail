import { useMemo, useState } from 'react'
import type { AuditEntry } from '../api/guardrail'
import { AuditEntryRow } from '../components/audit/AuditEntryRow'
import { Button } from '../components/ui/Button'
import { SearchInput } from '../components/ui/SearchInput'
import { useAgents } from '../hooks/useAgents'
import { matchesQuery } from '../hooks/useAgentSearch'
import { useAuditLog } from '../hooks/useAuditLog'

const PAGE_SIZE = 100
// The backend caps a single read at 500 entries.
const MAX_LIMIT = 500

/** Fleet-wide events belong to no agent; this is the name they search under. */
const FLEET_LABEL = 'Fleet'

export function AuditLog() {
  const [limit, setLimit] = useState(PAGE_SIZE)
  const [query, setQuery] = useState('')

  const entries = useAuditLog(limit)
  const agents = useAgents()

  // Resolve agent ids to names so a row reads as who acted, not a raw UUID.
  const agentNames = useMemo(() => {
    const map = new Map<string, string>()
    for (const agent of agents.data ?? []) map.set(agent.id, agent.name)
    return map
  }, [agents.data])

  // The search filters by the agent behind each entry, using the same predicate
  // the agent pages use. Entries are left in the API's newest-first order —
  // re-sorting a hash chain by name would destroy the sequence that makes it
  // readable as history.
  const visible = useMemo(() => {
    const list = entries.data ?? []
    if (query.trim() === '') return list
    return list.filter((entry) => {
      const name = entry.agent_id
        ? (agentNames.get(entry.agent_id) ?? entry.agent_id)
        : FLEET_LABEL
      return matchesQuery(name, query)
    })
  }, [entries.data, agentNames, query])

  const atEnd = (entries.data?.length ?? 0) < limit || limit >= MAX_LIMIT

  return (
    <div className="mx-auto max-w-6xl px-6 py-16">
      <div className="border-b border-border pb-6">
        <h1 className="text-2xl font-semibold tracking-tight">Audit Log</h1>
        <div className="mt-2 flex flex-wrap items-center justify-between gap-4">
          <p className="text-sm text-muted">
            Every authorization decision and operator action, in order, hash-chained so any later
            edit is detectable.
          </p>
          <SearchInput
            value={query}
            onChange={setQuery}
            placeholder="Filter by agent…"
            label="Filter audit entries by agent name"
            className="w-full sm:w-64"
          />
        </div>
      </div>

      {entries.isLoading && <p className="py-16 text-sm text-muted">Loading audit log…</p>}

      {entries.isError && (
        <p className="mt-8 rounded-lg border border-deny/30 bg-deny/5 px-4 py-3 text-sm text-deny">
          {(entries.error as Error).message}
        </p>
      )}

      {entries.data?.length === 0 && (
        <div className="mt-8 rounded-lg border border-dashed border-border-strong px-6 py-16 text-center">
          <h2 className="text-sm font-medium tracking-tight">Nothing recorded yet</h2>
          <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-muted">
            The log fills as agents request actions and operators change policy. Every allow and
            every deny lands here.
          </p>
        </div>
      )}

      {entries.data && entries.data.length > 0 && visible.length === 0 && (
        <p className="mt-8 rounded-lg border border-dashed border-border-strong px-6 py-12 text-center text-sm text-muted">
          No entry matches <span className="font-mono">{query}</span>.
        </p>
      )}

      {visible.length > 0 && (
        <>
          <ul className="mt-8 divide-y divide-border overflow-hidden rounded-lg border border-border">
            {visible.map((entry: AuditEntry) => (
              <AuditEntryRow key={entry.id} entry={entry} agentNames={agentNames} />
            ))}
          </ul>

          <div className="mt-4 flex items-center justify-between">
            <p className="font-mono text-[11px] text-muted">
              showing {visible.length}
              {query.trim() !== '' && ` of ${entries.data?.length ?? 0} fetched`}
              {query.trim() === '' && (atEnd ? ' (all)' : ` of ${limit}`)}
            </p>
            {!atEnd && (
              <Button
                variant="secondary"
                onClick={() => setLimit((l) => Math.min(MAX_LIMIT, l + PAGE_SIZE))}
              >
                Load more
              </Button>
            )}
          </div>
        </>
      )}
    </div>
  )
}
