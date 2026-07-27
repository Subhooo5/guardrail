import { X } from 'lucide-react'
import { useState, type KeyboardEvent } from 'react'

type TagInputProps = {
  label: string
  values: string[]
  onChange: (values: string[]) => void
  placeholder?: string
  hint?: string
}

/**
 * Free-text chip entry for allowed_actions and allowed_categories.
 *
 * Deliberately not a dropdown of preset options. Guardrail knows nothing about
 * any particular business domain — the action and category vocabularies are
 * whatever the operator's agents actually use, so the operator types them.
 *
 * Values are technical identifiers the Rego policy matches on, so they render
 * in mono.
 */
export function TagInput({ label, values, onChange, placeholder, hint }: TagInputProps) {
  const [draft, setDraft] = useState('')

  function commit(raw: string) {
    const value = raw.trim()
    if (value === '') return
    // Silently ignore duplicates: the allow-list is a set, and an operator
    // re-typing an existing value means they want it present, not doubled.
    if (!values.includes(value)) onChange([...values, value])
    setDraft('')
  }

  function handleKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'Enter' || e.key === ',') {
      e.preventDefault()
      commit(draft)
      return
    }
    // Backspace on an empty field removes the last chip — standard for this
    // control, and faster than reaching for the mouse.
    if (e.key === 'Backspace' && draft === '' && values.length > 0) {
      onChange(values.slice(0, -1))
    }
  }

  return (
    <div>
      <label className="text-sm font-medium tracking-tight">{label}</label>
      {hint && <p className="mt-1 text-xs text-muted">{hint}</p>}

      <div className="mt-2 flex flex-wrap items-center gap-1.5 rounded-md border border-border bg-background p-2 transition-colors duration-200 focus-within:border-border-strong">
        {values.map((value) => (
          <span
            key={value}
            className="inline-flex items-center gap-1 rounded bg-surface-raised px-2 py-0.5 font-mono text-xs"
          >
            {value}
            <button
              type="button"
              onClick={() => onChange(values.filter((v) => v !== value))}
              aria-label={`Remove ${value}`}
              className="text-muted transition-colors duration-200 hover:text-deny"
            >
              <X size={12} strokeWidth={2} />
            </button>
          </span>
        ))}

        <input
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={handleKeyDown}
          // Committing on blur stops a typed-but-unsubmitted value from being
          // silently dropped when the operator clicks Save.
          onBlur={() => commit(draft)}
          placeholder={values.length === 0 ? placeholder : ''}
          className="min-w-32 flex-1 bg-transparent px-1 py-0.5 font-mono text-xs outline-none placeholder:font-sans placeholder:text-muted"
        />
      </div>
    </div>
  )
}
