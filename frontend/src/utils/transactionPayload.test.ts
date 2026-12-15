import { describe, it, expect } from 'vitest'
import type { Transaction } from '../stores/transactions'
import { buildTransactionPayload } from './transactionPayload'

describe('buildTransactionPayload', () => {
  it('normalizes date to RFC 3339 and sets defaults for new transactions', () => {
    const payload = buildTransactionPayload({
      date: '2026-05-10',
      payee: '  Whole Foods  ',
      accountId: 2,
      amountCents: -4599,
      categoryId: 3,
      notes: 'groceries',
    })

    expect(payload).toEqual({
      date: '2026-05-10T00:00:00Z',
      payee: 'Whole Foods',
      payeeNormalized: 'Whole Foods',
      accountId: 2,
      amountCents: -4599,
      categoryId: 3,
      notes: 'groceries',
      isTransfer: false,
      importHash: '',
      importSource: 'manual',
    })
  })

  it('preserves payeeNormalized, isTransfer, importHash, and importSource when editing', () => {
    const existing = {
      id: 42,
      accountId: 2,
      date: '2026-05-10T00:00:00Z',
      amountCents: -10000,
      payee: 'AMZN MKTP US*1234',
      payeeNormalized: 'Amazon',
      notes: '',
      isTransfer: true,
      isReconciled: false,
      importHash: 'ofx-hash-1',
      importSource: 'ofx',
      createdAt: '2026-05-10T00:00:00Z',
      updatedAt: '2026-05-10T00:00:00Z',
    } as Transaction

    const payload = buildTransactionPayload(
      {
        date: '2026-05-10',
        payee: 'AMZN MKTP US*1234',
        accountId: 2,
        amountCents: -10000,
        categoryId: 8,
        notes: 'added note',
      },
      existing,
    )

    expect(payload.id).toBe(42)
    expect(payload.date).toBe('2026-05-10T00:00:00Z')
    expect(payload.payeeNormalized).toBe('Amazon')
    expect(payload.isTransfer).toBe(true)
    expect(payload.importHash).toBe('ofx-hash-1')
    expect(payload.importSource).toBe('ofx')
  })

  it('updates payeeNormalized when the user edits the payee text', () => {
    const existing = {
      id: 42,
      accountId: 2,
      date: '2026-05-10T00:00:00Z',
      amountCents: -500,
      payee: 'RAW BANK TEXT',
      payeeNormalized: 'Old Normalized',
      notes: '',
      isTransfer: false,
      isReconciled: false,
      importHash: 'csv-hash',
      importSource: 'csv',
    } as Transaction

    const payload = buildTransactionPayload(
      {
        date: '2026-05-10',
        payee: 'Blue Bottle Coffee',
        accountId: 2,
        amountCents: -500,
        notes: '',
      },
      existing,
    )

    expect(payload.payee).toBe('Blue Bottle Coffee')
    expect(payload.payeeNormalized).toBe('Blue Bottle Coffee')
    expect(payload.isTransfer).toBe(false)
  })
})
