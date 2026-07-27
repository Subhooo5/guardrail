import { Bot, UserCog } from 'lucide-react'
import { useState } from 'react'
import type { AuditEntry } from '../../api/guardrail'
import { centsToDisplay } from '../../lib/money'
import { DecisionBadge } from './DecisionBadge'

type AuditEntryRowProps = {
  entry: AuditEntry
  /** Agent id -> name, so the row shows who acted rather than a raw UUID. */
  agentNames: Map<string, string>
}

const REASON_TRUNCATE_AT = 110

export function AuditEntryRow({ entry, agentNames }: AuditEntryRowProps) {
  const [expanded, setExpanded] = useState(false)

  // Operator actions and agent evaluations share one chain, so the row carries
  // an explicit type marker rather than making the reader parse the action
  // string to work out which kind of event they are looking at.
  const isOperator = entry.category === 'operator'

  const who = entry.agent_id
    ? (agentNames.get(entry.agent_id) ?? `${entry.agent_id.slice(0, 8)}…`)
    : 'Fleet'

  const longReason = entry.reason.length > REASON_TRUNCATE_AT
  const shownReason =
    longReason && !expanded ? `${entry.reason.slice(0, REASON_TRUNCATE_AT)}…` : entry.reason

  return (
    <li
      className={`grid gap-3 px-5 py-3.5 sm:grid-cols-[auto_1fr_auto] sm:items-baseline ${
        isOperator ? 'bg-surface-raised/40' : ''
      }`}
    >
      <div className="flex items-center gap-2 sm:w-56 sm:shrink-0">
        {isOperator ? (
          <UserCog size={14} strokeWidth={1.75} className="shrink-0 text-accent" />
        ) : (
          <Bot size={14} strokeWidth={1.75} className="shrink-0 text-muted" />
        )}
        <time className="font-mono text-[11px] text-muted" dateTime={entry.created_at}>
          {new Date(entry.created_at).toLocaleTimeString()}
        </time>
        <span className="truncate text-xs" title={entry.agent_id ?? 'fleet-wide'}>
          {who}
        </span>
      </div>

      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-mono text-xs">{entry.action}</span>
          <span className="font-mono text-[11px] text-muted">{entry.category}</span>
          {isOperator && (
            <span className="rounded border border-accent/30 px-1.5 py-0.5 font-mono text-[10px] tracking-wide text-accent uppercase">
              operator
            </span>
          )}
        </div>

        <p className="mt-1 text-xs leading-relaxed text-muted">
          {shownReason}
          {longReason && (
            <button
              type="button"
              onClick={() => setExpanded((v) => !v)}
              className="ml-1 text-accent transition-colors duration-200 hover:text-accent-hover"
            >
              {expanded ? 'less' : 'more'}
            </button>
          )}
        </p>

        {entry.spend && (
          <p className="mt-1.5 font-mono text-[11px] text-muted">
            <span className="text-foreground">{centsToDisplay(entry.spend.amount_cents)}</span>
            {' of '}
            {centsToDisplay(entry.spend.spend_cap_cents)}
            {entry.spend.spent_after_cents !== null ? (
              <>
                {' · '}
                {centsToDisplay(
                  Math.max(0, entry.spend.spend_cap_cents - entry.spend.spent_after_cents),
                )}
                {' left'}
              </>
            ) : (
              // Null means the request was rejected before the spend check ran,
              // which is a different fact from "spent nothing".
              <> · budget untouched</>
            )}
          </p>
        )}
      </div>

      <div className="sm:justify-self-end">
        <DecisionBadge decision={entry.decision} />
      </div>
    </li>
  )
}
