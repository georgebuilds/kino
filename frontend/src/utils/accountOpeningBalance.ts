export const LIABILITY_ACCOUNT_TYPES = new Set(['credit_card', 'loan'])

export function isLiabilityAccountType(type: string): boolean {
  return LIABILITY_ACCOUNT_TYPES.has(type)
}

/**
 * Formats an account's stored openingBalanceCents for the numeric modal input.
 * Liabilities are stored with inverted sign (negative cents = amount owed,
 * positive cents = credit/overpayment) and displayed as owed amount so
 * parseOpeningBalanceInput(formatOpeningBalanceInput(c, t), t) === c.
 */
export function formatOpeningBalanceInput(openingBalanceCents: number, type: string): string {
  const cents = Number.isFinite(openingBalanceCents) ? openingBalanceCents : 0
  if (cents === 0) return '0.00'
  const displayCents = isLiabilityAccountType(type) ? -cents : cents
  return (displayCents / 100).toFixed(2)
}

/**
 * Parses the numeric opening balance input into signed integer cents.
 * For liabilities, positive input represents debt (stored as negative cents)
 * and negative input represents a credit/overpayment (stored as positive cents).
 */
export function parseOpeningBalanceInput(display: string, type: string): number {
  const raw = parseFloat(display || '0')
  const cents = Math.round((Number.isNaN(raw) ? 0 : raw) * 100)
  if (cents === 0) return 0
  return isLiabilityAccountType(type) ? -cents : cents
}
