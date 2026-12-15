import { describe, it, expect, beforeEach, vi } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'

const mocks = vi.hoisted(() => ({
  GetBudgetPage: vi.fn(),
  ListBudgets: vi.fn(),
  CreateBudget: vi.fn(),
  UpdateBudget: vi.fn(),
  DeleteBudget: vi.fn(),
}))

vi.mock('../../wailsjs/go/main/App', () => mocks)

import { useBudgetsStore } from './budgets'

describe('useBudgetsStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    mocks.GetBudgetPage.mockResolvedValue({
      lines: [],
      unbudgeted: [],
      totalBudgetCents: 0,
      totalSpentCents: 0,
    })
    mocks.ListBudgets.mockResolvedValue([
      {
        id: 7,
        categoryId: 3,
        amountCents: 25000,
        period: 'monthly',
        rollsOver: true,
        startDate: '2025-01-01',
      },
    ])
  })

  it('rolls year boundaries cleanly on prevMonth and nextMonth', async () => {
    const store = useBudgetsStore()
    store.year = 2025
    store.month = 1

    await store.prevMonth()
    expect(store.year).toBe(2024)
    expect(store.month).toBe(12)
    expect(mocks.GetBudgetPage).toHaveBeenLastCalledWith(2024, 12)

    await store.nextMonth()
    expect(store.year).toBe(2025)
    expect(store.month).toBe(1)
    expect(mocks.GetBudgetPage).toHaveBeenLastCalledWith(2025, 1)
  })

  it('loads raw budgets so editing preserves base budget metadata', async () => {
    const store = useBudgetsStore()
    await store.fetch()

    const raw = store.findRawById(7)
    expect(raw?.amountCents).toBe(25000)
    expect(raw?.rollsOver).toBe(true)
    expect(store.findRawById(999)).toBeNull()
  })

  it('fetches new month even while an earlier request is in flight and ignores stale responses', async () => {
    const store = useBudgetsStore()
    store.year = 2025
    store.month = 6

    let resolveFirst!: (val: any) => void
    const firstPage = new Promise(resolve => { resolveFirst = resolve })

    mocks.GetBudgetPage
      .mockReturnValueOnce(firstPage)
      .mockResolvedValueOnce({
        lines: [],
        unbudgeted: [],
        totalBudgetCents: 50000,
        totalSpentCents: 12000,
      })

    const initialFetch = store.fetch()
    const navFetch = store.prevMonth()

    await navFetch
    expect(store.year).toBe(2025)
    expect(store.month).toBe(5)
    expect(mocks.GetBudgetPage).toHaveBeenCalledTimes(2)
    expect(mocks.GetBudgetPage).toHaveBeenLastCalledWith(2025, 5)
    expect(store.page?.totalBudgetCents).toBe(50000)

    // Stale first response resolves late and must not overwrite May's data.
    resolveFirst({
      lines: [],
      unbudgeted: [],
      totalBudgetCents: 99999,
      totalSpentCents: 99999,
    })
    await initialFetch
    expect(store.page?.totalBudgetCents).toBe(50000)
    expect(store.loading).toBe(false)
  })
})
