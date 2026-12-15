import { describe, it, expect, beforeEach, vi } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import type { Account } from './accounts'

const mocks = vi.hoisted(() => ({
  ListAccounts: vi.fn(),
  CreateAccount: vi.fn(),
  UpdateAccount: vi.fn(),
  DeleteAccount: vi.fn(),
}))

vi.mock('../../wailsjs/go/main/App', () => mocks)

import { useAccountsStore } from './accounts'

function makeAccount(overrides: Partial<Account>): Account {
  return {
    id: 1,
    name: 'Checking',
    type: 'checking',
    institution: 'Bank',
    balanceCents: 0,
    openingBalanceCents: 0,
    currency: 'USD',
    isHidden: false,
    sortOrder: 0,
    createdAt: '',
    updatedAt: '',
    ...overrides,
  } as Account
}

describe('useAccountsStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('computes totalNetWorth, byType, and findById after fetch', async () => {
    mocks.ListAccounts.mockResolvedValue([
      makeAccount({ id: 1, name: 'Checking', type: 'checking', balanceCents: 150000 }),
      makeAccount({ id: 2, name: 'Savings', type: 'savings', balanceCents: 350000 }),
      makeAccount({ id: 3, name: 'Visa', type: 'credit_card', balanceCents: -45000 }),
    ])

    const store = useAccountsStore()
    await store.fetch()

    expect(store.initialised).toBe(true)
    expect(store.totalNetWorth).toBe(455000)
    expect(Object.keys(store.byType).sort()).toEqual(['checking', 'credit_card', 'savings'])
    expect(store.findById(2)?.name).toBe('Savings')
    expect(store.findById(999)).toBeNull()
  })

  it('updates local state on create, update, and remove', async () => {
    const created = makeAccount({ id: 10, name: 'Cash', type: 'cash', openingBalanceCents: 20000, balanceCents: 20000 })
    const refreshed = makeAccount({ id: 10, name: 'Cash', type: 'cash', openingBalanceCents: 30000, balanceCents: 25000 })
    mocks.CreateAccount.mockResolvedValue(created)
    mocks.UpdateAccount.mockResolvedValue(undefined)
    mocks.ListAccounts.mockResolvedValue([refreshed])
    mocks.DeleteAccount.mockResolvedValue(undefined)

    const store = useAccountsStore()
    await store.create(created)
    expect(store.accounts).toHaveLength(1)
    expect(store.totalNetWorth).toBe(20000)

    await store.update({ ...created, openingBalanceCents: 30000 } as Account)
    expect(mocks.ListAccounts).toHaveBeenCalledTimes(1)
    expect(store.accounts[0].openingBalanceCents).toBe(30000)
    expect(store.accounts[0].balanceCents).toBe(25000)
    expect(store.totalNetWorth).toBe(25000)

    await store.remove(10)
    expect(store.accounts).toHaveLength(0)
    expect(store.totalNetWorth).toBe(0)
  })
})
