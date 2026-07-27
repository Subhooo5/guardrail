import { Check, Copy, TriangleAlert } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { Agent } from '../../api/guardrail'
import { useCreateAgent } from '../../hooks/useCreateAgent'
import { Button } from '../ui/Button'

type AddAgentDialogProps = {
  open: boolean
  onClose: () => void
}

/**
 * Creates an agent, then shows its API key exactly once.
 *
 * The key is stored only as a SHA-256 digest server-side and cannot be read back
 * — so the dialog refuses to close on the key screen until the operator
 * acknowledges they have saved it. Losing it means deleting the agent and
 * starting over, and that is worth one deliberate click to avoid.
 */
export function AddAgentDialog({ open, onClose }: AddAgentDialogProps) {
  const [name, setName] = useState('')
  const [created, setCreated] = useState<Agent | null>(null)
  const [acknowledged, setAcknowledged] = useState(false)
  const [copied, setCopied] = useState(false)

  const createAgent = useCreateAgent()

  useEffect(() => {
    if (open) {
      setName('')
      setCreated(null)
      setAcknowledged(false)
      setCopied(false)
      createAgent.reset()
    }
    // createAgent identity is stable enough for a reset-on-open effect.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open])

  if (!open) return null

  async function handleCreate() {
    const agent = await createAgent.mutateAsync(name.trim())
    setCreated(agent)
  }

  async function handleCopy() {
    if (!created?.api_key) return
    try {
      await navigator.clipboard.writeText(created.api_key)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      // Clipboard can be blocked; the key is on screen and selectable anyway.
    }
  }

  // Dismissing is blocked while an unacknowledged key is on screen.
  const dismissable = created === null || acknowledged

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Add agent"
      className="fixed inset-0 z-50 flex items-center justify-center p-6"
    >
      <div
        className="absolute inset-0 bg-black/40"
        onClick={() => dismissable && onClose()}
        aria-hidden
      />

      <div className="relative w-full max-w-lg rounded-lg border border-border bg-surface p-6">
        {created === null ? (
          <>
            <h2 className="text-base font-semibold tracking-tight">Register an agent</h2>
            <p className="mt-2 text-sm leading-relaxed text-muted">
              The agent starts with an empty scope — it exists and may do nothing until you grant it
              actions, categories and a budget.
            </p>

            <label className="mt-5 block text-sm font-medium tracking-tight">Name</label>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && name.trim() !== '') void handleCreate()
              }}
              autoFocus
              placeholder="treasury-rebalancer"
              className="mt-2 w-full rounded-md border border-border bg-background px-3 py-2 font-mono text-sm outline-none transition-colors duration-200 focus:border-border-strong"
            />

            {createAgent.isError && (
              <p className="mt-3 text-sm text-deny">{(createAgent.error as Error).message}</p>
            )}

            <div className="mt-5 flex justify-end gap-2">
              <Button variant="ghost" onClick={onClose} disabled={createAgent.isPending}>
                Cancel
              </Button>
              <Button
                variant="primary"
                onClick={handleCreate}
                disabled={name.trim() === '' || createAgent.isPending}
              >
                {createAgent.isPending ? 'Creating…' : 'Create agent'}
              </Button>
            </div>
          </>
        ) : (
          <>
            <div className="flex items-start gap-2">
              <TriangleAlert size={18} strokeWidth={1.75} className="mt-0.5 shrink-0 text-halt" />
              <div>
                <h2 className="text-base font-semibold tracking-tight">
                  Save this key — it is shown once
                </h2>
                <p className="mt-2 text-sm leading-relaxed text-muted">
                  Guardrail stores only a hash of this key and cannot show it again. If it is lost,
                  the agent needs to be replaced.
                </p>
              </div>
            </div>

            <div className="mt-5">
              <p className="text-xs text-muted">
                API key for <span className="font-mono">{created.name}</span>
              </p>
              <div className="mt-2 flex items-start gap-2 rounded-md border border-border bg-background p-3">
                <code className="min-w-0 flex-1 font-mono text-xs break-all">
                  {created.api_key}
                </code>
                <Button variant="ghost" onClick={handleCopy} aria-label="Copy API key">
                  {copied ? <Check size={14} className="text-allow" /> : <Copy size={14} />}
                </Button>
              </div>
              <p className="mt-2 font-mono text-[11px] text-muted">agent id: {created.id}</p>
            </div>

            <label className="mt-5 flex cursor-pointer items-start gap-2 text-sm">
              <input
                type="checkbox"
                checked={acknowledged}
                onChange={(e) => setAcknowledged(e.target.checked)}
                className="mt-0.5 accent-[var(--gr-accent)]"
              />
              <span>I&rsquo;ve saved this key somewhere safe.</span>
            </label>

            <div className="mt-5 flex justify-end">
              <Button variant="primary" onClick={onClose} disabled={!acknowledged}>
                Done
              </Button>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
