import type { Decision } from '../../api/guardrail'

type DecisionBadgeProps = {
  decision: Decision
}

/**
 * Allow/deny outcome. These are the reserved enforcement colours from
 * DESIGN.md — they mean exactly one thing and are used nowhere else.
 */
const styles: Record<Decision, string> = {
  allow: 'border-allow/40 text-allow bg-allow/10',
  deny: 'border-deny/40 text-deny bg-deny/10',
}

export function DecisionBadge({ decision }: DecisionBadgeProps) {
  return (
    <span
      className={`inline-flex items-center rounded border px-1.5 py-0.5 font-mono text-[11px] tracking-wide uppercase ${styles[decision]}`}
    >
      {decision}
    </span>
  )
}
