import type { ReactNode } from 'react'

type CardProps = {
  children: ReactNode
  className?: string
}

/** Neutral surface primitive. Borders carry the structure; no shadows, no gradients. */
export function Card({ children, className = '' }: CardProps) {
  return (
    <div
      className={`rounded-lg border border-border bg-surface p-5 transition-colors duration-200 hover:border-border-strong ${className}`}
    >
      {children}
    </div>
  )
}
