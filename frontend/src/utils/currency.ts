/**
 * Currency formatting helpers for int64-cent monetary values.
 * All arithmetic stays in integer cents until display formatting.
 */

export interface FormatMoneyOptions {
  /** Include decimal cents (default: true). */
  decimals?: boolean
  /** Prefix positive amounts with '+' (default: false). */
  showPlus?: boolean
}

/**
 * Formats an integer cent amount as a US dollar string (e.g. -1250 -> "-$12.50").
 */
export function formatMoney(cents: number, options: FormatMoneyOptions = {}): string {
  const { decimals = true, showPlus = false } = options
  const normalized = Object.is(cents, -0) ? 0 : cents
  const abs = Math.abs(normalized)
  const digits = decimals ? 2 : 0
  const formatted = (abs / 100).toLocaleString('en-US', {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  })

  if (normalized < 0) return `-$${formatted}`
  if (showPlus && normalized > 0) return `+$${formatted}`
  return `$${formatted}`
}

/**
 * Formats an integer cent amount rounded to whole dollars (e.g. 125000 -> "$1,250").
 */
export function formatWholeDollars(cents: number, showPlus = false): string {
  return formatMoney(cents, { decimals: false, showPlus })
}

/**
 * Parses a decimal dollar input string into integer cents, returning null if invalid.
 */
export function parseDollarsToCents(input: string): number | null {
  const cleaned = input.trim().replace(/[$,\s]/g, '')
  if (!cleaned || !/^-?\d+(\.\d{1,2})?$/.test(cleaned)) {
    return null
  }
  const negative = cleaned.startsWith('-')
  const unsigned = negative ? cleaned.slice(1) : cleaned
  const [wholeStr, fracStr = ''] = unsigned.split('.')
  const whole = Number.parseInt(wholeStr, 10)
  const frac = Number.parseInt(fracStr.padEnd(2, '0'), 10)
  if (!Number.isSafeInteger(whole) || !Number.isSafeInteger(frac)) {
    return null
  }
  const cents = whole * 100 + frac
  if (!Number.isSafeInteger(cents)) {
    return null
  }
  return negative ? (cents === 0 ? 0 : -cents) : cents
}
