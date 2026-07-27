import { Activity, ArrowRight, CircleSlash, Gauge, ScrollText, ShieldCheck } from 'lucide-react'
import { Link } from 'react-router-dom'
import { Card } from '../components/ui/Card'

// What an operator has to supply before Guardrail can decide anything.
const steps = [
  {
    n: '01',
    title: 'Register an agent',
    body: 'Create it on the Policies page. Guardrail returns an API key once — the agent sends it with every request.',
  },
  {
    n: '02',
    title: 'Define what it may do',
    body: 'List the actions and categories it is allowed to take. Anything you do not list is denied by default.',
  },
  {
    n: '03',
    title: 'Set a spend cap',
    body: 'Give it a daily budget in dollars. It resets at 00:00 UTC, and a cap of zero means no budget at all.',
  },
]

// The five capabilities Guardrail exists to deliver.
const features = [
  {
    Icon: ShieldCheck,
    title: 'Permission model',
    body: 'Granular, configurable scopes that define exactly which actions each agent may take.',
  },
  {
    Icon: Gauge,
    title: 'Spend caps',
    body: 'Dynamic budget limits enforced in real time across every deployed agent.',
  },
  {
    Icon: CircleSlash,
    title: 'Revocation & emergency stop',
    body: 'Instantly halt a single agent or the entire fleet the moment something looks wrong.',
  },
  {
    Icon: Activity,
    title: 'Operator dashboard',
    body: 'Configure policy, watch live agent activity, and inspect decisions as they happen.',
  },
  {
    Icon: ScrollText,
    title: 'Benchmark harness',
    body: 'Validates enforcement accuracy and measures the latency Guardrail adds per action.',
  },
]

export function Home() {
  return (
    <div className="mx-auto max-w-6xl px-6">
      <section className="animate-rise border-b border-border py-20 sm:py-28">
        <p className="mb-5 font-mono text-xs tracking-widest text-muted uppercase">
          Control plane for autonomous agents
        </p>
        <h1 className="max-w-3xl text-4xl leading-[1.1] font-semibold tracking-tight text-balance sm:text-5xl">
          Real-time governance for autonomous financial agents.
        </h1>
        <p className="mt-5 max-w-2xl text-lg leading-relaxed text-muted">
          Guardrail sits between your agents and the actions they take — enforcing permissions and
          spend limits on every request, and letting an operator revoke access or halt the fleet
          instantly.
        </p>
      </section>

      <section className="border-b border-border py-16">
        {/* Placeholder for the control-plane diagram. Replaced with a real SVG later. */}
        <div className="flex h-56 items-center justify-center rounded-lg border border-dashed border-border-strong bg-surface-raised sm:h-72">
          <span className="font-mono text-xs tracking-wide text-muted">
            control-plane diagram — agent → guardrail → execution (coming soon)
          </span>
        </div>
      </section>

      <section className="border-b border-border py-16">
        <h2 className="text-lg font-medium tracking-tight">Getting output from Guardrail</h2>
        <p className="mt-3 max-w-2xl text-sm leading-relaxed text-muted">
          The Fleet page is the operator console: it shows every agent, what each one is permitted
          to do, how much of today&rsquo;s budget it has spent, and gives you the switches to revoke
          a single agent or halt the whole fleet. It needs three things from you first.
        </p>

        <ol className="mt-8 grid gap-4 sm:grid-cols-3">
          {steps.map(({ n, title, body }) => (
            <li key={n} className="rounded-lg border border-border bg-surface p-5">
              <span className="font-mono text-xs text-accent">{n}</span>
              <h3 className="mt-3 text-lg font-medium tracking-tight">{title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted">{body}</p>
            </li>
          ))}
        </ol>

        <Link
          to="/fleet"
          className="mt-8 inline-flex items-center gap-2 rounded-md bg-accent px-4 py-2 text-sm font-medium text-accent-foreground transition-colors duration-200 hover:bg-accent-hover"
        >
          Open the Fleet dashboard
          <ArrowRight size={15} strokeWidth={2} />
        </Link>
      </section>

      <section className="py-16">
        <h2 className="text-lg font-medium tracking-tight">What Guardrail does</h2>
        <p className="mt-1 text-sm text-muted">Five capabilities.</p>

        <div className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {features.map(({ Icon, title, body }) => (
            <Card key={title}>
              <Icon size={18} strokeWidth={1.75} className="text-accent" />
              <h3 className="mt-4 text-xl font-medium tracking-tight">{title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-muted">{body}</p>
            </Card>
          ))}
        </div>
      </section>
    </div>
  )
}
