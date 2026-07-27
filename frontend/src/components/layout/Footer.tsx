import { GithubIcon, LinkedinIcon, TwitterIcon } from '../ui/BrandIcons'

// Placeholder hrefs — real links land in a later pass.
const socials = [
  { href: '#', label: 'GitHub', Icon: GithubIcon },
  { href: '#', label: 'LinkedIn', Icon: LinkedinIcon },
  { href: '#', label: 'Twitter', Icon: TwitterIcon },
]

export function Footer() {
  return (
    <footer className="border-t border-border">
      <div className="mx-auto flex max-w-6xl flex-col gap-4 px-6 py-8 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-sm text-muted">Made for Codestreet 2026</p>

        <div className="flex items-center gap-5">
          <span className="text-sm text-muted">Subhodeep Chatterjee</span>
          <div className="flex items-center gap-1">
            {socials.map(({ href, label, Icon }) => (
              <a
                key={label}
                href={href}
                aria-label={label}
                target="_blank"
                rel="noreferrer noopener"
                className="inline-flex h-8 w-8 items-center justify-center rounded-md text-muted transition-colors duration-200 hover:text-foreground"
              >
                <Icon size={16} />
              </a>
            ))}
          </div>
        </div>
      </div>
    </footer>
  )
}
