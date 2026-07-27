import { useEffect, useState } from 'react'
import { centsToInput, displayToCents } from '../../lib/money'

type CentsInputProps = {
  label: string
  valueCents: number
  onChange: (cents: number) => void
  hint?: string
}

/**
 * Dollar-denominated input over an integer-cents value.
 *
 * While the field has focus the draft string is the source of truth, so what the
 * operator typed is exactly what they see: "5" stays "5", not "5.00". Cents flow
 * outward on every keystroke, but nothing flows back in until focus leaves —
 * otherwise the round-trip through the parent would rewrite the field mid-word.
 *
 * Normalisation to two decimals happens once, on blur.
 */
export function CentsInput({ label, valueCents, onChange, hint }: CentsInputProps) {
  const [draft, setDraft] = useState(() => centsToInput(valueCents))
  const [focused, setFocused] = useState(false)

  // Adopt the external value only while the operator is not typing. This also
  // performs the on-blur normalisation: focus drops, the effect re-runs, and the
  // draft is rewritten from the committed cents as "12.00".
  useEffect(() => {
    if (!focused) setDraft(centsToInput(valueCents))
  }, [valueCents, focused])

  return (
    <div>
      <label className="text-sm font-medium tracking-tight">{label}</label>
      {hint && <p className="mt-1 text-xs text-muted">{hint}</p>}

      <div className="mt-2 flex items-center rounded-md border border-border bg-background transition-colors duration-200 focus-within:border-border-strong">
        <span className="pl-3 font-mono text-sm text-muted">$</span>
        <input
          inputMode="decimal"
          value={draft}
          onFocus={() => setFocused(true)}
          onChange={(e) => {
            setDraft(e.target.value)
            onChange(displayToCents(e.target.value))
          }}
          onBlur={() => {
            // Commit first so the effect normalises from the final value.
            onChange(displayToCents(draft))
            setFocused(false)
          }}
          className="w-full bg-transparent px-2 py-2 font-mono text-sm outline-none"
        />
      </div>
    </div>
  )
}
