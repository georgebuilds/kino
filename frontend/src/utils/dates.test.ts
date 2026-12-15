import { describe, it, expect } from 'vitest'
import { formatTransactionDate, toRfc3339Date } from './dates'

describe('toRfc3339Date', () => {
  it('converts YYYY-MM-DD strings to RFC 3339 UTC midnight', () => {
    expect(toRfc3339Date('2026-03-15')).toBe('2026-03-15T00:00:00Z')
    expect(toRfc3339Date(' 2026-04-01 ')).toBe('2026-04-01T00:00:00Z')
  })

  it('preserves existing RFC 3339 timestamps and empty strings', () => {
    expect(toRfc3339Date('2026-03-15T00:00:00Z')).toBe('2026-03-15T00:00:00Z')
    expect(toRfc3339Date('2026-03-15T12:30:00-05:00')).toBe('2026-03-15T12:30:00-05:00')
    expect(toRfc3339Date('')).toBe('')
  })
})

describe('formatTransactionDate', () => {
  it('preserves the stored calendar day for UTC midnight timestamps without local-offset shift', () => {
    const now = new Date(2026, 2, 20, 12, 0, 0) // Mar 20, 2026 local noon
    expect(formatTransactionDate('2026-03-15T00:00:00Z', now)).toBe('Mar 15')
    expect(formatTransactionDate('2026-03-15', now)).toBe('Mar 15')
  })

  it('renders Today and Yesterday based on calendar date', () => {
    const now = new Date(2026, 2, 20, 22, 30, 0) // Mar 20, 2026 late evening local
    expect(formatTransactionDate('2026-03-20T00:00:00Z', now)).toBe('Today')
    expect(formatTransactionDate('2026-03-19T00:00:00Z', now)).toBe('Yesterday')
  })

  it('returns empty string for empty or invalid input', () => {
    expect(formatTransactionDate('')).toBe('')
    expect(formatTransactionDate('not-a-date')).toBe('')
  })
})
