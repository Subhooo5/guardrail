import { OctagonX, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { useEmergencyStop } from '../../hooks/useEmergencyStop'
import { useResumeFleet } from '../../hooks/useResumeFleet'
import { useSystemState } from '../../hooks/useSystemState'
import { Button } from '../ui/Button'
import { ConfirmDialog } from '../ui/ConfirmDialog'

/**
 * The fleet-wide kill switch.
 *
 * State is read from the server rather than tracked locally, so the control
 * reflects a stop triggered from anywhere — another operator, a script, a curl
 * call — not just one this browser initiated.
 */
export function EmergencyStopControl() {
  const [dialog, setDialog] = useState<'stop' | 'resume' | null>(null)

  const systemState = useSystemState()
  const emergencyStop = useEmergencyStop()
  const resumeFleet = useResumeFleet()

  const active = systemState.data?.emergency_stop_active ?? false
  const pending = emergencyStop.isPending || resumeFleet.isPending
  const error = (emergencyStop.error ?? resumeFleet.error) as Error | null

  async function handleConfirm(reason: string) {
    if (dialog === 'stop') await emergencyStop.mutateAsync(reason)
    else await resumeFleet.mutateAsync(reason)
    setDialog(null)
  }

  return (
    <>
      <div
        className={`rounded-lg border p-5 transition-colors duration-200 ${
          active ? 'border-halt/50 bg-halt/5' : 'border-border bg-surface'
        }`}
      >
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex min-w-0 items-start gap-3">
            {active ? (
              <OctagonX size={20} strokeWidth={1.75} className="mt-0.5 shrink-0 text-halt" />
            ) : (
              <ShieldCheck size={20} strokeWidth={1.75} className="mt-0.5 shrink-0 text-muted" />
            )}

            <div className="min-w-0">
              <h2 className="text-sm font-medium tracking-tight">
                {active ? 'Fleet halted' : 'Fleet operating normally'}
              </h2>

              {active ? (
                <>
                  <p className="mt-1 text-sm leading-relaxed text-muted">
                    Every agent request is being denied before it is evaluated.
                  </p>
                  {systemState.data?.activated_reason && (
                    <p className="mt-2 text-sm">
                      <span className="text-muted">Reason: </span>
                      {systemState.data.activated_reason}
                    </p>
                  )}
                  {systemState.data?.activated_at && (
                    <p className="mt-1 font-mono text-[11px] text-muted">
                      halted {new Date(systemState.data.activated_at).toLocaleString()}
                    </p>
                  )}
                </>
              ) : (
                <p className="mt-1 text-sm leading-relaxed text-muted">
                  Halts every agent in the fleet immediately. Individual permissions and budgets are
                  left untouched, so resuming restores exactly the previous state.
                </p>
              )}
            </div>
          </div>

          <div className="shrink-0">
            {active ? (
              <Button variant="primary" onClick={() => setDialog('resume')}>
                Resume fleet
              </Button>
            ) : (
              <Button variant="danger" onClick={() => setDialog('stop')}>
                <OctagonX size={14} strokeWidth={2} />
                Emergency stop
              </Button>
            )}
          </div>
        </div>
      </div>

      <ConfirmDialog
        open={dialog === 'stop'}
        title="Halt the entire fleet?"
        description="Every agent's requests will be denied immediately, before any permission or budget check runs. This takes effect on the next request each agent makes."
        confirmLabel="Halt the fleet"
        confirmVariant="danger"
        pending={pending}
        error={error?.message ?? null}
        onConfirm={handleConfirm}
        onCancel={() => setDialog(null)}
      />

      <ConfirmDialog
        open={dialog === 'resume'}
        title="Resume the fleet?"
        description="Agents return to their configured permissions and spend caps. Individually revoked agents stay revoked."
        confirmLabel="Resume fleet"
        confirmVariant="primary"
        pending={pending}
        error={error?.message ?? null}
        onConfirm={handleConfirm}
        onCancel={() => setDialog(null)}
      />
    </>
  )
}
