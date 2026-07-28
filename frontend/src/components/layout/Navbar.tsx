import { NavLink } from 'react-router-dom'
import { ThemeToggle } from './ThemeToggle'

const links = [
  { to: '/policies', label: 'Policies' },
  { to: '/fleet', label: 'Fleet' },
  { to: '/audit', label: 'Audit Log' },
  { to: '/benchmarks', label: 'Benchmarks' },
]

export function Navbar() {
  return (
    <header className="sticky top-0 z-50 border-b border-border bg-background/80 backdrop-blur-sm">
      <nav className="mx-auto flex h-14 max-w-6xl items-center justify-between px-6">
        <NavLink to="/" className="flex items-center gap-2">
          <span
            aria-hidden
            className="h-3.5 w-3.5 rounded-[3px] border-2 border-accent"
          />
          <span className="text-[20px] font-semibold tracking-tight">Guardrail</span>
        </NavLink>

        <div className="flex items-center gap-1">
          {links.map((link) => (
            <NavLink
              key={link.to}
              to={link.to}
              className={({ isActive }) =>
                [
                  'rounded-md px-3 py-1.5 text-l transition-colors duration-200',
                  isActive ? 'text-foreground' : 'text-muted hover:text-foreground',
                ].join(' ')
              }
            >
              {link.label}
            </NavLink>
          ))}
          <div className="ml-3">
            <ThemeToggle />
          </div>
        </div>
      </nav>
    </header>
  )
}
