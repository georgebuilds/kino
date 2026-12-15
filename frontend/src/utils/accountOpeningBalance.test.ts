import { describe, it, expect } from 'vitest'
import {
  formatOpeningBalanceInput,
  isLiabilityAccountType,
  parseOpeningBalanceInput,
} from './accountOpeningBalance'

describe('accountOpeningBalance', () => {
  it('identifies credit_card and loan as liability types', () => {
    expect(isLiabilityAccountType('credit_card')).toBe(true)
    expect(isLiabilityAccountType('loan')).toBe(true)
    expect(isLiabilityAccountType('checking')).toBe(false)
    expect(isLiabilityAccountType('savings')).toBe(false)
  })

  it('formats asset and liability opening balances for editing', () => {
    expect(formatOpeningBalanceInput(150025, 'checking')).toBe('1500.25')
    expect(formatOpeningBalanceInput(-2500, 'checking')).toBe('-25.00')
    expect(formatOpeningBalanceInput(0, 'checking')).toBe('0.00')
    expect(formatOpeningBalanceInput(-45000, 'credit_card')).toBe('450.00')
    expect(formatOpeningBalanceInput(5000, 'credit_card')).toBe('-50.00')
    expect(formatOpeningBalanceInput(0, 'loan')).toBe('0.00')
  })

  it('parses asset and liability opening balances into signed integer cents', () => {
    expect(parseOpeningBalanceInput('1500.25', 'checking')).toBe(150025)
    expect(parseOpeningBalanceInput('-25.00', 'checking')).toBe(-2500)
    expect(parseOpeningBalanceInput('450.00', 'credit_card')).toBe(-45000)
    expect(parseOpeningBalanceInput('-50.00', 'credit_card')).toBe(5000)
    expect(parseOpeningBalanceInput('0.00', 'loan')).toBe(0)
    expect(Object.is(parseOpeningBalanceInput('0', 'loan'), -0)).toBe(false)
    expect(parseOpeningBalanceInput('', 'checking')).toBe(0)
  })

  it('round-trips positive, zero, and negative opening balances for asset and liability types', () => {
    const samples = [-123456, -5000, -1, 0, 1, 5000, 123456]
    const types = ['checking', 'savings', 'credit_card', 'loan']

    for (const type of types) {
      for (const cents of samples) {
        const formatted = formatOpeningBalanceInput(cents, type)
        const parsed = parseOpeningBalanceInput(formatted, type)
        expect(parsed).toBe(cents)
        expect(Object.is(parsed, -0)).toBe(false)
      }
    }
  })
})
