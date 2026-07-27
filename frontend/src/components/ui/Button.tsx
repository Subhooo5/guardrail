import type { ButtonHTMLAttributes, ReactNode } from 'react'

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger'

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: Variant
  children: ReactNode
}

// Borders and surface carry the structure; only `primary` and `danger` take a
// fill, so a page never has two controls competing for the same attention.
const variants: Record<Variant, string> = {
  primary: 'bg-accent text-accent-foreground hover:bg-accent-hover border border-transparent',
  secondary: 'border border-border-strong text-foreground hover:bg-surface-raised',
  ghost: 'border border-transparent text-muted hover:text-foreground hover:bg-surface-raised',
  danger: 'bg-deny text-white hover:opacity-90 border border-transparent',
}

export function Button({ variant = 'secondary', className = '', children, ...props }: ButtonProps) {
  return (
    <button
      {...props}
      className={`inline-flex items-center justify-center gap-2 rounded-md px-3 py-1.5 text-sm font-medium transition-colors duration-200 disabled:cursor-not-allowed disabled:opacity-50 ${variants[variant]} ${className}`}
    >
      {children}
    </button>
  )
}
