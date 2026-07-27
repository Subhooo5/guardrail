import { useEffect, useState } from 'react'
import { Button } from './Button'

type ConfirmDialogProps = {
  open: boolean
  title: string
  description?: string
  confirmLabel: string
  /** `danger` for halting actions; `primary` for restorative ones. */
  confirmVariant?: 'primary' | 'danger'
  reasonRequired?: boolean
  reasonLabel?: string
  pending?: boolean
  error?: string | null
  onConfirm: (reason: string) => void
  onCancel: () => void
}

/**
 * Modal for the four operator actions that need a written justification.
 *
 * The reason is not decoration: it lands in the audit chain as the operator's
 * own account of why they halted or restored something, and it is the only part
 * of that record a human writes.
 */
export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel,
  confirmVariant = 'danger',
  reasonRequired = true,
  reasonLabel = 'Reason',
  pending = false,
  error = null,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  const [reason, setReason] = useState('')

  // Reset between openings so a previous reason is never silently reused.
  useEffect(() => {
    if (open) setReason('')
  }, [open])

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !pending) onCancel()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, pending, onCancel])

  if (!open) return null

  const canConfirm = !pending && (!reasonRequired || reason.trim() !== '')

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="fixed inset-0 z-50 flex items-center justify-center p-6"
    >
      <div
        className="absolute inset-0 bg-black/40"
        onClick={() => !pending && onCancel()}
        aria-hidden
      />

      <div className="relative w-full max-w-md rounded-lg border border-border bg-surface p-6">
        <h2 className="text-base font-semibold tracking-tight">{title}</h2>
        {description && <p className="mt-2 text-sm leading-relaxed text-muted">{description}</p>}

        <label className="mt-5 block text-sm font-medium tracking-tight">
          {reasonLabel}
          {!reasonRequired && <span className="ml-1 font-normal text-muted">(optional)</span>}
        </label>
        <textarea
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          rows={3}
          autoFocus
          placeholder="Recorded in the audit log"
          className="mt-2 w-full resize-none rounded-md border border-border bg-background px-3 py-2 text-sm outline-none transition-colors duration-200 focus:border-border-strong"
        />

        {error && <p className="mt-3 text-sm text-deny">{error}</p>}

        <div className="mt-5 flex justify-end gap-2">
          <Button variant="ghost" onClick={onCancel} disabled={pending}>
            Cancel
          </Button>
          <Button
            variant={confirmVariant}
            onClick={() => onConfirm(reason.trim())}
            disabled={!canConfirm}
          >
            {pending ? 'Working…' : confirmLabel}
          </Button>
        </div>
      </div>
    </div>
  )
}
