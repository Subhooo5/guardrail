import { Search, X } from 'lucide-react'

type SearchInputProps = {
  value: string
  onChange: (value: string) => void
  placeholder?: string
  /** Accessible name; the control is icon-labelled rather than text-labelled. */
  label?: string
  className?: string
}

/**
 * Name filter. Shared by Policies, Fleet and the Audit Log so all three look and
 * behave the same.
 *
 * Agent names are operator-chosen identifiers, so the field renders in mono to
 * match how those names appear everywhere else.
 */
export function SearchInput({
  value,
  onChange,
  placeholder = 'Search agents…',
  label = 'Search agents by name',
  className = '',
}: SearchInputProps) {
  return (
    <div
      className={`flex items-center gap-2 rounded-md border border-border bg-background px-2.5 transition-colors duration-200 focus-within:border-border-strong ${className}`}
    >
      <Search size={14} strokeWidth={1.75} className="shrink-0 text-muted" />
      <input
        type="search"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-label={label}
        placeholder={placeholder}
        className="w-full bg-transparent py-1.5 font-mono text-xs outline-none placeholder:font-sans placeholder:text-muted [&::-webkit-search-cancel-button]:appearance-none"
      />
      {value !== '' && (
        <button
          type="button"
          onClick={() => onChange('')}
          aria-label="Clear search"
          className="shrink-0 text-muted transition-colors duration-200 hover:text-foreground"
        >
          <X size={13} strokeWidth={2} />
        </button>
      )}
    </div>
  )
}
