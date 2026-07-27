/**
 * Money conversion, in exactly one place.
 *
 * The backend speaks integer cents everywhere and never accepts a float, because
 * an enforcement boundary compared with approximate arithmetic is not a
 * boundary. The UI is the only layer that deals in dollars, so the conversion
 * lives here and nowhere else.
 */

/** Formats integer cents for display: 1234 -> "$12.34". */
export function centsToDisplay(cents: number): string {
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: 'USD',
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(cents / 100)
}

/** Formats integer cents without the currency symbol: 1234 -> "12.34". */
export function centsToInput(cents: number): string {
  return (cents / 100).toFixed(2)
}

/**
 * Parses operator-typed dollars into integer cents. Tolerates "$", commas and
 * surrounding whitespace. Returns 0 for anything unparseable — the caller
 * validates emptiness, not format.
 *
 * Rounds rather than truncates so "0.015" does not silently become 1 cent.
 */
export function displayToCents(input: string): number {
  const cleaned = input.replace(/[$,\s]/g, '')
  if (cleaned === '') return 0

  const dollars = Number(cleaned)
  if (!Number.isFinite(dollars)) return 0

  return Math.round(dollars * 100)
}

/** Percentage of a cap consumed, clamped to 0–100. A zero cap reads as full. */
export function spendPercent(spentCents: number, capCents: number): number {
  if (capCents <= 0) return spentCents > 0 ? 100 : 0
  return Math.min(100, Math.max(0, (spentCents / capCents) * 100))
}
