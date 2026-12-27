import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  GetBudgetPage,
  ListBudgets,
  CreateBudget,
  UpdateBudget,
  DeleteBudget,
} from '../../bindings/kino/app'
import type * as main from '../../bindings/kino/models'
import type * as models from '../../bindings/kino/internal/models/models'

export type BudgetPage      = main.BudgetPage
export type BudgetLine      = main.BudgetLine
export type UnbudgetedLine  = main.UnbudgetedLine
export type Budget          = models.Budget

export const useBudgetsStore = defineStore('budgets', () => {
  const page       = ref<BudgetPage | null>(null)
  const rawBudgets = ref<Budget[]>([])
  const loading    = ref(false)
  const error      = ref<string | null>(null)

  // Active month
  const now = new Date()
  const year  = ref(now.getFullYear())
  const month = ref(now.getMonth() + 1)

  // ── Actions ───────────────────────────────────────────────────────────────

  let seq = 0

  async function fetch() {
    const my = ++seq
    loading.value = true
    error.value   = null
    try {
      const [pageData, budgets] = await Promise.all([
        GetBudgetPage(year.value, month.value),
        ListBudgets(),
      ])
      if (my !== seq) return
      page.value = pageData
      rawBudgets.value = budgets ?? []
    } catch (e: any) {
      if (my !== seq) return
      error.value = e?.message ?? 'Failed to load budgets'
    } finally {
      if (my === seq) loading.value = false
    }
  }

  function findRawById(id: number): Budget | null {
    return rawBudgets.value.find(b => b.id === id) ?? null
  }

  async function prevMonth() {
    if (month.value === 1) { month.value = 12; year.value-- }
    else month.value--
    await fetch()
  }

  async function nextMonth() {
    if (month.value === 12) { month.value = 1; year.value++ }
    else month.value++
    await fetch()
  }

  async function create(b: Omit<Budget, 'id'>) {
    const created = await CreateBudget(b as Budget)
    await fetch() // refetch so progress is correct
    return created
  }

  async function update(b: Budget) {
    await UpdateBudget(b)
    await fetch()
  }

  async function remove(id: number) {
    await DeleteBudget(id)
    if (page.value) {
      page.value = {
        ...page.value,
        lines: page.value.lines?.filter(l => l.id !== id) ?? [],
      } as BudgetPage
    }
    rawBudgets.value = rawBudgets.value.filter(b => b.id !== id)
    await fetch()
  }

  return {
    page, rawBudgets, loading, error, year, month,
    fetch, findRawById, prevMonth, nextMonth,
    create, update, remove,
  }
})
