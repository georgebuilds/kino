import { describe, it, expect } from 'vitest'
import { formatMoney, formatWholeDollars, parseDollarsToCents } from './currency'

describe('formatMoney', () => {
  it('formats positive, negative, and zero cent amounts', () => {
    expect(formatMoney(0)).toBe('$0.00')
    expect(formatMoney(-0)).toBe('$0.00')
    expect(formatMoney(105)).toBe('$1.05')
    expect(formatMoney(1245000)).toBe('$12,450.00')
    expect(formatMoney(-4250)).toBe('-$42.50')
  })

  it('supports optional plus sign for positive values', () => {
    expect(formatMoney(500, { showPlus: true })).toBe('+$5.00')
    expect(formatMoney(0, { showPlus: true })).toBe('$0.00')
    expect(formatMoney(-500, { showPlus: true })).toBe('-$5.00')
  })

  it('formats whole dollars without decimal places', () => {
    expect(formatWholeDollars(125000)).toBe('$1,250')
    expect(formatWholeDollars(-9900)).toBe('-$99')
    expect(formatWholeDollars(5000, true)).toBe('+$50')
  })
})

describe('parseDollarsToCents', () => {
  it('parses valid dollar strings without floating-point drift', () => {
    expect(parseDollarsToCents('19.99')).toBe(1999)
    expect(parseDollarsToCents('$1,234.56')).toBe(123456)
    expect(parseDollarsToCents('-0.10')).toBe(-10)
    expect(parseDollarsToCents('42')).toBe(4200)
    expect(parseDollarsToCents('42.5')).toBe(4250)
    expect(parseDollarsToCents('-0.00')).toBe(0)
  })

  it('rejects malformed or sub-cent inputs', () => {
    expect(parseDollarsToCents('')).toBeNull()
    expect(parseDollarsToCents('abc')).toBeNull()
    expect(parseDollarsToCents('12.345')).toBeNull()
    expect(parseDollarsToCents('--5')).toBeNull()
  })
})
