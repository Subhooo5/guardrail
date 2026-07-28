import { Gauge, Play } from 'lucide-react'
import { useState } from 'react'
import {
  DEFAULT_ACTIONS_PER_AGENT,
  MAX_ACTIONS_PER_AGENT,
  type BenchmarkRun,
} from '../api/guardrail'
import { Button } from '../components/ui/Button'
import { useAgents } from '../hooks/useAgents'
import { useBenchmarks } from '../hooks/useBenchmarks'
import { useRunBenchmark } from '../hooks/useRunBenchmark'

/**
 * Turns the typed string into a usable count. An empty or unparseable field
 * falls back to the default rather than blocking the run, and the value is
 * clamped to the same maximum the backend enforces.
 */
function parseActions(raw: string): number {
  const parsed = Math.trunc(Number(raw.trim()))
  if (!Number.isFinite(parsed) || parsed < 1) return DEFAULT_ACTIONS_PER_AGENT
  return Math.min(MAX_ACTIONS_PER_AGENT, parsed)
}

function Stat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="bg-surface px-5 py-4">
      <dt className="text-xs text-muted">{label}</dt>
      <dd className="mt-1 font-mono text-xl tracking-tight">{value}</dd>
      {hint && <p className="mt-1 font-mono text-[11px] text-muted">{hint}</p>}
    </div>
  )
}

function LatestRun({ run }: { run: BenchmarkRun }) {
  return (
    <div className="rounded-lg border border-border">
      <div className="flex flex-wrap items-baseline justify-between gap-3 border-b border-border px-5 py-4">
        <h2 className="text-sm font-medium tracking-tight">Latest run</h2>
        <time className="font-mono text-[11px] text-muted" dateTime={run.started_at}>
          {new Date(run.started_at).toLocaleString()}
        </time>
      </div>

      <dl className="grid grid-cols-2 gap-px bg-border sm:grid-cols-3 lg:grid-cols-5">
        <Stat
          label="Accuracy"
          value={`${run.accuracy_pct}%`}
          hint={`${run.correct_decisions}/${run.actions_run} correct`}
        />
        <Stat label="p50 latency" value={`${run.latency_p50_ms} ms`} />
        <Stat label="p95 latency" value={`${run.latency_p95_ms} ms`} />
        <Stat label="p99 latency" value={`${run.latency_p99_ms} ms`} />
        <Stat
          label="Actions"
          value={String(run.actions_run)}
          hint={`${run.agent_count} agents`}
        />
      </dl>

      {run.per_agent_breakdown.length > 0 && (
        <div className="border-t border-border px-5 py-4">
          <p className="text-xs text-muted">Per agent</p>
          <ul className="mt-2 space-y-1">
            {run.per_agent_breakdown.map((a) => (
              <li key={a.agent_id} className="flex items-baseline justify-between gap-4 text-xs">
                <span className="truncate">{a.agent_name}</span>
                <span className="shrink-0 font-mono text-muted">
                  {a.actions} actions · {a.accuracy_pct}%
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}

export function Benchmarks() {
  // Held as the raw string the operator is typing. Clamping on every keystroke
  // is what caused "200" to land as "1200": an emptied field snapped back to the
  // minimum, and the next digits appended to it. Parse once, at the point of use.
  const [actionsDraft, setActionsDraft] = useState(String(DEFAULT_ACTIONS_PER_AGENT))
  const [selectedIds, setSelectedIds] = useState<string[]>([])

  const agents = useAgents()
  const benchmarks = useBenchmarks()
  const runBenchmark = useRunBenchmark()

  // Only non-revoked agents are meaningful: a revoked agent's every outcome is
  // deny, which measures the short-circuit and nothing else.
  const selectable = (agents.data ?? []).filter((a) => a.revoked_at === null)
  const runs = benchmarks.data?.runs ?? []
  const latest = benchmarks.data?.latest ?? null

  function handleRun() {
    runBenchmark.mutate({
      actions_per_agent: parseActions(actionsDraft),
      // Omitting the list means "every non-revoked agent" on the backend.
      ...(selectedIds.length > 0 ? { agent_ids: selectedIds } : {}),
    })
  }

  function toggle(id: string) {
    setSelectedIds((ids) => (ids.includes(id) ? ids.filter((v) => v !== id) : [...ids, id]))
  }

  return (
    <div className="mx-auto max-w-6xl px-6 py-16">
      <div className="border-b border-border pb-6">
        <h1 className="text-2xl font-semibold tracking-tight">Benchmarks</h1>
        <p className="mt-2 max-w-2xl text-sm leading-relaxed text-muted">
          Puts synthetic actions through the real enforcement path — the same policy engine,
          revocation state and spend logic agents hit — and reports whether Guardrail decided what
          the policy says it should, and how long each decision took. Runs never touch the audit log
          or an agent&rsquo;s real budget.
        </p>
      </div>

      <div className="mt-8 rounded-lg border border-border bg-surface p-5">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <label className="text-sm font-medium tracking-tight" htmlFor="actions-per-agent">
              Actions per agent
            </label>
            <p className="mt-1 text-xs text-muted">
              Capped at {MAX_ACTIONS_PER_AGENT} so a run stays interactive.
            </p>
            <input
              id="actions-per-agent"
              type="number"
              min={1}
              max={MAX_ACTIONS_PER_AGENT}
              value={actionsDraft}
              // No clamping here: an empty field has to stay empty mid-edit, or
              // the operator cannot replace the value by clearing it first.
              onChange={(e) => setActionsDraft(e.target.value)}
              onBlur={() => setActionsDraft(String(parseActions(actionsDraft)))}
              className="mt-2 w-36 rounded-md border border-border bg-background px-3 py-2 font-mono text-sm outline-none transition-colors duration-200 focus:border-border-strong"
            />
          </div>

          <Button variant="primary" onClick={handleRun} disabled={runBenchmark.isPending}>
            {runBenchmark.isPending ? (
              'Running…'
            ) : (
              <>
                <Play size={14} strokeWidth={2} />
                Run benchmark
              </>
            )}
          </Button>
        </div>

        {selectable.length > 0 && (
          <div className="mt-5 border-t border-border pt-4">
            <p className="text-xs text-muted">
              Agents — none selected runs the whole fleet ({selectable.length} agents)
            </p>
            <div className="mt-2 flex flex-wrap gap-1.5">
              {selectable.map((agent) => {
                const on = selectedIds.includes(agent.id)
                return (
                  <button
                    key={agent.id}
                    type="button"
                    onClick={() => toggle(agent.id)}
                    className={`rounded border px-2 py-0.5 font-mono text-xs transition-colors duration-200 ${
                      on
                        ? 'border-accent/50 bg-accent-subtle text-accent'
                        : 'border-border text-muted hover:border-border-strong hover:text-foreground'
                    }`}
                  >
                    {agent.name}
                  </button>
                )
              })}
            </div>
          </div>
        )}

        {runBenchmark.isPending && (
          <p className="mt-4 text-sm text-muted">
            Running synchronously — this takes a few seconds for large action counts.
          </p>
        )}

        {runBenchmark.isError && (
          <p className="mt-4 rounded-md border border-deny/30 bg-deny/5 px-3 py-2 text-sm text-deny">
            {(runBenchmark.error as Error).message}
          </p>
        )}
      </div>

      {benchmarks.isLoading && <p className="py-16 text-sm text-muted">Loading past runs…</p>}

      {latest && (
        <div className="mt-8">
          <LatestRun run={latest} />
        </div>
      )}

      {!benchmarks.isLoading && runs.length === 0 && (
        <div className="mt-8 rounded-lg border border-dashed border-border-strong px-6 py-16 text-center">
          <Gauge size={20} strokeWidth={1.5} className="mx-auto text-muted" />
          <h2 className="mt-3 text-sm font-medium tracking-tight">No runs yet</h2>
          <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-muted">
            Run the benchmark to measure enforcement accuracy and the latency Guardrail adds to an
            agent action.
          </p>
        </div>
      )}

      {runs.length > 1 && (
        <div className="mt-8">
          <h2 className="text-sm font-medium tracking-tight">History</h2>
          <ul className="mt-3 divide-y divide-border overflow-hidden rounded-lg border border-border">
            {runs.slice(1).map((run) => (
              <li
                key={run.id}
                className="flex flex-wrap items-baseline justify-between gap-3 px-5 py-3"
              >
                <time className="font-mono text-[11px] text-muted" dateTime={run.started_at}>
                  {new Date(run.started_at).toLocaleString()}
                </time>
                <span className="font-mono text-xs text-muted">
                  <span className="text-foreground">{run.accuracy_pct}%</span> accuracy ·{' '}
                  {run.actions_run} actions · {run.agent_count} agents · p50 {run.latency_p50_ms}ms ·
                  p99 {run.latency_p99_ms}ms
                </span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  )
}
