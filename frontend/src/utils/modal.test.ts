import { describe, it, expect, vi } from 'vitest'
import { formatErrorMessage, runModalSave } from './modal'

describe('formatErrorMessage', () => {
  it('handles Wails string rejections, Error instances, and fallbacks', () => {
    expect(formatErrorMessage('database is locked', 'fallback')).toBe('database is locked')
    expect(formatErrorMessage(new Error('network error'), 'fallback')).toBe('network error')
    expect(formatErrorMessage({ message: 'custom error' }, 'fallback')).toBe('custom error')
    expect(formatErrorMessage(null, 'fallback')).toBe('fallback')
    expect(formatErrorMessage('   ', 'fallback')).toBe('fallback')
  })
})

describe('runModalSave', () => {
  it('resets busy and exposes error message when save rejects', async () => {
    const state = { busy: { value: false }, error: { value: null as string | null } }
    const saveFn = vi.fn().mockRejectedValue('no file open')

    const ok = await runModalSave(saveFn, { id: 1 }, state, 'Failed to save')

    expect(ok).toBe(false)
    expect(state.busy.value).toBe(false)
    expect(state.error.value).toBe('no file open')
  })

  it('clears previous error and resets busy when save resolves', async () => {
    const state = { busy: { value: false }, error: { value: 'old error' as string | null } }
    const saveFn = vi.fn().mockResolvedValue(undefined)

    const ok = await runModalSave(saveFn, { id: 1 }, state, 'Failed to save')

    expect(ok).toBe(true)
    expect(state.busy.value).toBe(false)
    expect(state.error.value).toBeNull()
  })
})
