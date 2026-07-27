import { RadialBar, RadialBarChart, PolarAngleAxis } from 'recharts'
import { centsToDisplay, spendPercent } from '../../lib/money'

type SpendGaugeProps = {
  spentCents: number
  capCents: number
  loading?: boolean
}

/**
 * Today's spend against the agent's daily cap.
 *
 * The ring is deliberately small and unlabelled — the figures beside it are the
 * information, and they render in mono because they are exact amounts an
 * operator may need to read digit by digit.
 *
 * Fixed dimensions rather than ResponsiveContainer: one of these renders per
 * agent card and re-renders on every poll, so it stays cheap.
 */
export function SpendGauge({ spentCents, capCents, loading = false }: SpendGaugeProps) {
  const percent = spendPercent(spentCents, capCents)
  const remaining = Math.max(0, capCents - spentCents)

  // Warm the ring as the budget runs down. Amber is the halt colour: at 100%
  // the agent is effectively stopped for the rest of the UTC day.
  const fill =
    percent >= 100 ? 'var(--gr-halt)' : percent >= 75 ? 'var(--gr-halt)' : 'var(--gr-accent)'

  return (
    <div className="flex items-center gap-4">
      <div className="relative shrink-0" style={{ width: 64, height: 64 }}>
        <RadialBarChart
          width={64}
          height={64}
          innerRadius={24}
          outerRadius={32}
          data={[{ value: percent }]}
          startAngle={90}
          endAngle={-270}
        >
          <PolarAngleAxis type="number" domain={[0, 100]} tick={false} axisLine={false} />
          <RadialBar
            dataKey="value"
            cornerRadius={8}
            fill={fill}
            background={{ fill: 'var(--gr-surface-raised)' }}
            isAnimationActive={false}
          />
        </RadialBarChart>
        <span className="pointer-events-none absolute inset-0 flex items-center justify-center font-mono text-[10px] text-muted">
          {capCents > 0 ? `${Math.round(percent)}%` : '—'}
        </span>
      </div>

      <dl className="min-w-0 flex-1 space-y-0.5 text-xs">
        <div className="flex justify-between gap-3">
          <dt className="text-muted">Spent</dt>
          <dd className="font-mono">{loading ? '—' : centsToDisplay(spentCents)}</dd>
        </div>
        <div className="flex justify-between gap-3">
          <dt className="text-muted">Cap</dt>
          <dd className="font-mono">{loading ? '—' : centsToDisplay(capCents)}</dd>
        </div>
        <div className="flex justify-between gap-3">
          <dt className="text-muted">Remaining</dt>
          <dd className="font-mono">{loading ? '—' : centsToDisplay(remaining)}</dd>
        </div>
      </dl>
    </div>
  )
}
