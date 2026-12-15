import type { Transaction } from '../stores/transactions'
import { toRfc3339Date } from './dates'

export interface TransactionFormInput {
  date: string
  payee: string
  accountId: number
  amountCents: number
  categoryId?: number
  notes: string
}

/**
 * Builds the Transaction payload submitted from TransactionModal while
 * preserving metadata fields (isTransfer, payeeNormalized, importHash,
 * importSource) on edits.
 */
export function buildTransactionPayload(
  input: TransactionFormInput,
  existing?: Transaction,
): Partial<Transaction> {
  const trimmedPayee = input.payee.trim()
  const payeeUnchanged = existing != null && trimmedPayee === existing.payee.trim()
  const payeeNormalized = payeeUnchanged
    ? (existing.payeeNormalized || trimmedPayee)
    : trimmedPayee

  return {
    ...(existing ? { id: existing.id } : {}),
    date:            toRfc3339Date(input.date),
    payee:           trimmedPayee,
    payeeNormalized,
    accountId:       input.accountId,
    amountCents:     input.amountCents,
    categoryId:      input.categoryId,
    notes:           input.notes,
    isTransfer:      existing?.isTransfer ?? false,
    importHash:      existing?.importHash ?? '',
    importSource:    existing?.importSource ?? 'manual',
  }
}
