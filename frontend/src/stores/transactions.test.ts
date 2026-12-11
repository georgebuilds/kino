import { beforeEach, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useTransactionsStore, type Transaction } from './transactions'

const mocks = vi.hoisted(() => ({
  ListTransactions: vi.fn(),
  CreateTransaction: vi.fn(),
  UpdateTransaction: vi.fn(),
}))
vi.mock('../../wailsjs/go/main/App', () => mocks)

const { ListTransactions, CreateTransaction, UpdateTransaction } = mocks

beforeEach(() => {
  setActivePinia(createPinia())
  vi.resetAllMocks()
})

function page(id: number, total: number) {
  return { transactions: [{ id } as Transaction], total }
}

it('ignores repeated pagination while a page is pending', async () => {
  const store = useTransactionsStore()
  ListTransactions.mockResolvedValueOnce(page(1, 2)).mockResolvedValue(page(2, 2))
  await store.fetch()

  await Promise.all([store.fetchNextPage(), store.fetchNextPage()])

  expect(ListTransactions).toHaveBeenCalledTimes(2)
  expect(store.transactions.map(tx => tx.id)).toEqual([1, 2])
})

it('drops a pending page when a filtered refresh supersedes it', async () => {
  const store = useTransactionsStore()
  let finishPage!: (result: ReturnType<typeof page>) => void
  const pending = new Promise<ReturnType<typeof page>>(resolve => { finishPage = resolve })
  ListTransactions.mockResolvedValueOnce(page(1, 2))
    .mockReturnValueOnce(pending)
    .mockResolvedValueOnce(page(3, 1))
  await store.fetch()
  const next = store.fetchNextPage()

  store.filter.search = 'new filter'
  await store.fetch()
  finishPage(page(2, 2))
  await next

  expect(ListTransactions).toHaveBeenLastCalledWith(expect.objectContaining({ offset: 0, search: 'new filter' }))
  expect(store.transactions.map(tx => tx.id)).toEqual([3])
  expect(store.total).toBe(1)
})

it('pages from refreshed results after creating a backdated transaction', async () => {
  const store = useTransactionsStore()
  const backdated = { id: 4, date: '2025-01-01' } as Transaction
  ListTransactions.mockResolvedValueOnce(page(1, 3))
    .mockResolvedValueOnce(page(1, 4))
    .mockResolvedValueOnce(page(2, 4))
  CreateTransaction.mockResolvedValue(backdated)

  await store.fetch()
  await store.create(backdated)
  await store.fetchNextPage()

  expect(ListTransactions.mock.calls.map(([filter]) => filter.offset)).toEqual([0, 0, 1])
  expect(store.transactions.map(tx => tx.id)).toEqual([1, 2])
  expect(store.total).toBe(4)
})

it('fills gaps when an updated transaction leaves the active category filter', async () => {
  const store = useTransactionsStore()
  store.filter.categoryId = 10
  ListTransactions.mockResolvedValueOnce(page(1, 2)).mockResolvedValueOnce(page(2, 1))
  UpdateTransaction.mockResolvedValue(undefined)

  await store.fetch()
  await store.update({ id: 1, categoryId: 20 } as Transaction)

  expect(ListTransactions).toHaveBeenLastCalledWith(expect.objectContaining({ categoryId: 10, offset: 0 }))
  expect(store.transactions.map(tx => tx.id)).toEqual([2])
  expect(store.total).toBe(1)
})

it('cannot append old results when changing filters fails', async () => {
  const store = useTransactionsStore()
  ListTransactions.mockResolvedValueOnce(page(1, 2))
    .mockRejectedValueOnce(new Error('Connection closed'))
    .mockResolvedValueOnce(page(2, 2))

  await store.fetch()
  store.filter.search = 'new filter'
  await store.fetch()
  await store.fetchNextPage()

  expect(ListTransactions).toHaveBeenCalledTimes(2)
  expect(store.transactions).toEqual([])
  expect(store.total).toBe(0)
  expect(store.error).toBe('Connection closed')
})
