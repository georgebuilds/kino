import { describe, it, expect, beforeEach, vi } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import type { Category } from './categories'

const mocks = vi.hoisted(() => ({
  ListCategories: vi.fn(),
  CreateCategory: vi.fn(),
  UpdateCategory: vi.fn(),
  DeleteCategory: vi.fn(),
  GetCategoryTransactionCount: vi.fn(),
}))

vi.mock('../../wailsjs/go/main/App', () => mocks)

import { useCategoriesStore } from './categories'

function makeCat(overrides: Partial<Category>): Category {
  return {
    id: 1,
    name: 'Cat',
    color: '#1A8A61',
    icon: 'tag',
    isIncome: false,
    isSystem: false,
    sortOrder: 0,
    ...overrides,
  } as Category
}

describe('useCategoriesStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('builds a 3-level tree and computes depths and eligibleParents', async () => {
    mocks.ListCategories.mockResolvedValue([
      makeCat({ id: 1, name: 'Income', isIncome: true, sortOrder: 0 }),
      makeCat({ id: 2, name: 'Transfers', sortOrder: 1 }),
      makeCat({ id: 3, name: 'Food', sortOrder: 2 }),
      makeCat({ id: 4, name: 'Dining', parentId: 3, sortOrder: 1 }),
      makeCat({ id: 5, name: 'Coffee', parentId: 4, sortOrder: 1 }),
      makeCat({ id: 6, name: 'Orphan', parentId: 999, sortOrder: 3 }),
    ])

    const store = useCategoriesStore()
    await store.fetch()

    expect(store.depth(3)).toBe(0)
    expect(store.depth(4)).toBe(1)
    expect(store.depth(5)).toBe(2)
    expect(store.depth(6)).toBe(0)

    // Income and Transfers are excluded from expenseCategories.
    expect(store.expenseCategories.map(c => c.name)).toEqual(['Food', 'Dining', 'Coffee', 'Orphan'])
    expect(store.incomeCategories.map(c => c.name)).toEqual(['Income'])

    // Max depth nodes (id 5) cannot be parents; editing id 3 excludes 3, 4, 5.
    const eligibleForNew = store.eligibleParents().map(c => c.id)
    expect(eligibleForNew).not.toContain(5)
    expect(eligibleForNew).toContain(3)
    expect(eligibleForNew).toContain(4)

    const eligibleForEditFood = store.eligibleParents(3).map(c => c.id)
    expect(eligibleForEditFood).not.toContain(3)
    expect(eligibleForEditFood).not.toContain(4)
    expect(eligibleForEditFood).not.toContain(5)
    expect(eligibleForEditFood).toContain(6)
  })
})
