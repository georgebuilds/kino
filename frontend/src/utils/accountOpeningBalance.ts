export const LIABILITY_ACCOUNT_TYPES = new Set(['credit_card', 'loan'])

export function isLiabilityAccountType(type: string): boolean {
  return LIABILITY_ACCOUNT_TYPES.has(type)
}

/**
 * Formats an account's stored openingBalanceCents for the numeric modal input.
 * Liabilities are stored as negative cents (amount owed) and displayed as a
 * positive number to match the modal prompt.
 */
export function formatOpeningBalanceInput(openingBalanceCents: number, type: string): string {
  const cents = Number.isFinite(openingBalanceCents) ? openingBalanceCents : 0
  if (isLiabilityAccountType(type)) {
    const displayCents = cents <= 0 ? Math.abs(cents) : -cents
    return (displayCents / 100).toFixed(2)
  }
  return (cents / 100).toFixed(2)
}

/**
 * Parses the numeric opening balance input into signed integer cents.
 * Liabilities are stored as negative cents (amount owed).
 */
export function parseOpeningBalanceInput(display: string, type: string): number {
  const raw = parseFloat(display || '0')
  const cents = Math.round((Number.isNaN(raw) ? 0 : raw) * 100)
  if (cents === 0) return 0
  return isLiabilityAccountType(type) ? -Math.abs(cents) : cents
}
