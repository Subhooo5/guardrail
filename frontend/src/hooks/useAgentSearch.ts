import { useMemo, useState } from 'react'
import type { Agent } from '../api/guardrail'

/**
 * Case-insensitive substring match on a name.
 *
 * Exported so the audit log can reuse the exact same rule when filtering by the
 * agent behind an entry — the three search boxes must behave identically, and
 * that only holds if they share one predicate.
 */
export function matchesQuery(name: string, query: string): boolean {
  const trimmed = query.trim().toLowerCase()
  if (trimmed === '') return true
  return name.toLowerCase().includes(trimmed)
}

/** Ascending by name, case-insensitive so "Zeta" and "alpha" order sensibly. */
function byName(a: Agent, b: Agent): number {
  return a.name.localeCompare(b.name, undefined, { sensitivity: 'base' })
}

/**
 * Client-side name filter over an already-fetched agents list.
 *
 * Filtering happens here rather than server-side because the list is already
 * loaded and polling anyway — a search endpoint would add a round-trip and a
 * second source of truth for no gain at this scale.
 *
 * Results are always sorted by name, filtered or not, so the ordering does not
 * shift as the operator types.
 */
export function useAgentSearch(agents: Agent[] | undefined) {
  const [query, setQuery] = useState('')

  const results = useMemo(() => {
    const list = agents ?? []
    return list.filter((agent) => matchesQuery(agent.name, query)).sort(byName)
  }, [agents, query])

  return { query, setQuery, results }
}
