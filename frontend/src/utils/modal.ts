export function formatErrorMessage(err: unknown, fallback: string): string {
  if (typeof err === 'string' && err.trim().length > 0) {
    return err
  }
  if (err instanceof Error && err.message.trim().length > 0) {
    return err.message
  }
  if (err && typeof err === 'object' && 'message' in err) {
    const msg = (err as { message?: unknown }).message
    if (typeof msg === 'string' && msg.trim().length > 0) {
      return msg
    }
  }
  return fallback
}

export async function runModalSave<T>(
  saveFn: (payload: T) => Promise<void>,
  payload: T,
  state: { busy: { value: boolean }; error: { value: string | null } },
  fallbackError: string,
): Promise<boolean> {
  state.error.value = null
  state.busy.value = true
  try {
    await saveFn(payload)
    return true
  } catch (err: unknown) {
    state.error.value = formatErrorMessage(err, fallbackError)
    return false
  } finally {
    state.busy.value = false
  }
}
