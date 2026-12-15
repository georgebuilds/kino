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

    // Max depth nodes (id 5) cannot be parents; editing id 3 (subtree height 2) has no legal parent.
    const eligibleForNew = store.eligibleParents().map(c => c.id)
    expect(eligibleForNew).not.toContain(5)
    expect(eligibleForNew).toContain(3)
    expect(eligibleForNew).toContain(4)

    const eligibleForEditFood = store.eligibleParents(3).map(c => c.id)
    expect(eligibleForEditFood).not.toContain(3)
    expect(eligibleForEditFood).not.toContain(4)
    expect(eligibleForEditFood).not.toContain(5)
    expect(eligibleForEditFood).not.toContain(6)
    expect(eligibleForEditFood).toEqual([])

    // Editing id 4 (Dining -> Coffee, subtree height 1) can only attach under depth-0 roots.
    const eligibleForEditDining = store.eligibleParents(4).map(c => c.id)
    expect(eligibleForEditDining).toContain(3)
    expect(eligibleForEditDining).toContain(6)
    expect(eligibleForEditDining).not.toContain(4)
    expect(eligibleForEditDining).not.toContain(5)

    // Editing id 5 (Coffee, leaf height 0) can attach under depth-0 or depth-1 nodes.
    const eligibleForEditCoffee = store.eligibleParents(5).map(c => c.id)
    expect(eligibleForEditCoffee).toContain(3)
    expect(eligibleForEditCoffee).toContain(4)
    expect(eligibleForEditCoffee).toContain(6)
    expect(eligibleForEditCoffee).not.toContain(5)
  })

  it('excludes depth-1 parents when reparenting a category that has children', async () => {
    mocks.ListCategories.mockResolvedValue([
      makeCat({ id: 1, name: 'ParentA', sortOrder: 1 }),
      makeCat({ id: 2, name: 'ChildA', parentId: 1, sortOrder: 1 }),
      makeCat({ id: 3, name: 'ParentB', sortOrder: 2 }),
      makeCat({ id: 4, name: 'ChildB', parentId: 3, sortOrder: 1 }),
    ])

    const store = useCategoriesStore()
    await store.fetch()

    // ParentA has child ChildA (subtree height 1): it can move under ParentB (depth 0 -> ChildA at depth 2),
    // but NOT under ChildB (depth 1 -> ChildA would land at depth 3).
    const eligible = store.eligibleParents(1).map(c => c.id)
    expect(eligible).toEqual([3])
  })
})
