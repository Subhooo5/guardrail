import { useState } from 'react'
import type { Agent } from '../../api/guardrail'
import { useUpdateAgentPolicy } from '../../hooks/useUpdateAgentPolicy'
import { Button } from '../ui/Button'
import { CentsInput } from '../ui/CentsInput'
import { TagInput } from '../ui/TagInput'

type AgentPolicyFormProps = {
  agent: Agent
  onDone?: () => void
}

/**
 * Edits one agent's scope and daily cap.
 *
 * The PUT replaces the whole policy rather than patching it, so this form always
 * submits all three fields — clearing a list here really does revoke that
 * permission, which is the behaviour an operator narrowing a scope expects.
 */
export function AgentPolicyForm({ agent, onDone }: AgentPolicyFormProps) {
  const [actions, setActions] = useState<string[]>(agent.allowed_actions)
  const [categories, setCategories] = useState<string[]>(agent.allowed_categories)
  const [capCents, setCapCents] = useState<number>(agent.spend_cap_cents)

  const updatePolicy = useUpdateAgentPolicy()

  const dirty =
    JSON.stringify(actions) !== JSON.stringify(agent.allowed_actions) ||
    JSON.stringify(categories) !== JSON.stringify(agent.allowed_categories) ||
    capCents !== agent.spend_cap_cents

  async function handleSave() {
    await updatePolicy.mutateAsync({
      id: agent.id,
      scope: {
        allowed_actions: actions,
        allowed_categories: categories,
        spend_cap_cents: capCents,
      },
    })
    onDone?.()
  }

  return (
    <div className="mt-4 space-y-4 border-t border-border pt-4">
      <TagInput
        label="Allowed actions"
        values={actions}
        onChange={setActions}
        placeholder="transfer, read_balance…"
        hint="Type any action your agents use, then press Enter. An empty list denies everything."
      />

      <TagInput
        label="Allowed categories"
        values={categories}
        onChange={setCategories}
        placeholder="payments, treasury…"
        hint="An action is permitted only if its category is allowed too."
      />

      <CentsInput
        label="Daily spend cap"
        valueCents={capCents}
        onChange={setCapCents}
        hint="Resets at 00:00 UTC. $0.00 means no budget granted — every spend is denied."
      />

      {updatePolicy.isError && (
        <p className="text-sm text-deny">{(updatePolicy.error as Error).message}</p>
      )}

      <div className="flex items-center justify-end gap-2">
        {onDone && (
          <Button variant="ghost" onClick={onDone} disabled={updatePolicy.isPending}>
            Cancel
          </Button>
        )}
        <Button
          variant="primary"
          onClick={handleSave}
          disabled={!dirty || updatePolicy.isPending}
        >
          {updatePolicy.isPending ? 'Saving…' : 'Save policy'}
        </Button>
      </div>
    </div>
  )
}
