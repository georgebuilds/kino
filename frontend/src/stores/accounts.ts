import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import {
  ListAccounts,
  CreateAccount,
  UpdateAccount,
  DeleteAccount,
} from '../../bindings/kino/app'
import type * as models from '../../bindings/kino/internal/models/models'

export type Account = models.Account

export const useAccountsStore = defineStore('accounts', () => {
  const accounts   = ref<Account[]>([])
  const loading    = ref(false)
  const error      = ref<string | null>(null)
  const initialised = ref(false)

  // ── Derived ──────────────────────────────────────────────────────────────

  const totalNetWorth = computed(() =>
    accounts.value.reduce((sum, a) => sum + a.balanceCents, 0)
  )

  const byType = computed(() => {
    const map: Record<string, Account[]> = {}
    for (const a of accounts.value) {
      ;(map[a.type] ??= []).push(a)
    }
    return map
  })

  // ── Actions ───────────────────────────────────────────────────────────────

  let seq = 0

  async function fetch() {
    const my = ++seq
    loading.value = true
    error.value   = null
    try {
      const list = await ListAccounts()
      if (my !== seq) return
      accounts.value = list ?? []
    } catch (e: any) {
      if (my !== seq) return
      error.value = e?.message ?? 'Failed to load accounts'
    } finally {
      if (my === seq) {
        loading.value     = false
        initialised.value = true
      }
    }
  }

  async function create(draft: Omit<Account, 'id' | 'createdAt' | 'updatedAt'>) {
    const created = await CreateAccount(draft as Account)
    accounts.value.push(created)
    return created
  }

  async function update(acc: Account) {
    await UpdateAccount(acc)
    await fetch()
  }

  async function remove(id: number) {
    await DeleteAccount(id)
    accounts.value = accounts.value.filter(a => a.id !== id)
  }

  function findById(id: number) {
    return accounts.value.find(a => a.id === id) ?? null
  }

  return {
    accounts, loading, error, initialised,
    totalNetWorth, byType,
    fetch, create, update, remove, findById,
  }
})
