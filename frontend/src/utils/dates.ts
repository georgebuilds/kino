const DATE_ONLY_RE = /^\d{4}-\d{2}-\d{2}$/
const DATE_PREFIX_RE = /^\d{4}-\d{2}-\d{2}/

/**
 * Formats a local calendar date as YYYY-MM-DD.
 */
export function localCalendarDate(d: Date): string {
  const y = String(d.getFullYear()).padStart(4, '0')
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

/**
 * Normalizes a YYYY-MM-DD calendar date string to RFC 3339 UTC midnight
 * so Go time.Time JSON unmarshaling accepts it over Wails RPCs.
 */
export function toRfc3339Date(value: string): string {
  const trimmed = value.trim()
  if (!trimmed) return ''
  if (DATE_ONLY_RE.test(trimmed)) {
    return `${trimmed}T00:00:00Z`
  }
  return trimmed
}

/**
 * Formats a transaction ISO date string (YYYY-MM-DD or RFC 3339 UTC midnight)
 * without timezone-offset day shifts by anchoring calendar dates at local noon.
 */
export function formatTransactionDate(iso: string, now: Date = new Date()): string {
  if (!iso) return ''

  const d = DATE_PREFIX_RE.test(iso)
    ? new Date(`${iso.substring(0, 10)}T12:00:00`)
    : new Date(iso)
  if (Number.isNaN(d.getTime())) return ''

  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate(), 12, 0, 0)
  const yesterday = new Date(today)
  yesterday.setDate(yesterday.getDate() - 1)

  const targetKey = localCalendarDate(d)
  if (targetKey === localCalendarDate(today)) return 'Today'
  if (targetKey === localCalendarDate(yesterday)) return 'Yesterday'
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}
