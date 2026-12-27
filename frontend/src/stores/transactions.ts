import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  ListTransactions,
  CreateTransaction,
  UpdateTransaction,
  DeleteTransaction,
} from '../../bindings/kino/app'
import type * as models from '../../bindings/kino/internal/models/models'
import type * as db from '../../bindings/kino/internal/db/models'

export type Transaction = models.Transaction
export type Filter      = db.TxFilter

const DEFAULT_LIMIT = 100

export const useTransactionsStore = defineStore('transactions', () => {
  const transactions = ref<Transaction[]>([])
  const total        = ref(0)
  const loading      = ref(false)
  const error        = ref<string | null>(null)

  // Active filter — mutate then call fetch()
  const filter = ref<Filter>({
    accountId:  null,
    categoryId: null,
    dateFrom:   '',
    dateTo:     '',
    search:     '',
    limit:      DEFAULT_LIMIT,
    offset:     0,
  })

  // ── Actions ───────────────────────────────────────────────────────────────

  let seq = 0
  let loadedFilter: Filter | undefined

  async function fetchPage(append: boolean) {
    const request: Filter = {
      ...(loadedFilter && append ? loadedFilter : filter.value),
      offset: append ? transactions.value.length : 0,
    }
    const my = ++seq
    loading.value = true
    error.value   = null
    try {
      const page = await ListTransactions(request)
      if (my !== seq) return
      transactions.value = append ? [...transactions.value, ...page.transactions] : page.transactions
      total.value        = page.total
      loadedFilter       = request
    } catch (e: any) {
      if (my !== seq) return
      if (!append) {
        transactions.value = []
        total.value = 0
        loadedFilter = undefined
      }
      error.value = e?.message ?? 'Failed to load transactions'
    } finally {
      if (my === seq) loading.value = false
    }
  }

  function fetch() {
    return fetchPage(false)
  }

  async function fetchNextPage() {
    if (!loadedFilter || loading.value || transactions.value.length >= total.value) return
    await fetchPage(true)
  }

  function resetFilter() {
    filter.value = {
      accountId:  null,
      categoryId: null,
      dateFrom:   '',
      dateTo:     '',
      search:     '',
      limit:      DEFAULT_LIMIT,
      offset:     0,
    }
  }

  async function create(draft: Omit<Transaction, 'id' | 'createdAt' | 'updatedAt'>) {
    const created = await CreateTransaction(draft as Transaction)
    await fetch()
    return created
  }

  async function update(t: Transaction) {
    await UpdateTransaction(t)
    await fetch()
  }

  async function remove(id: number) {
    await DeleteTransaction(id)
    await fetch()
  }

  return {
    transactions, total, loading, error, filter,
    fetch, fetchNextPage, resetFilter,
    create, update, remove,
  }
})
