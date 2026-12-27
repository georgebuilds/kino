import { computed, ref } from 'vue'
import { formatErrorMessage } from '../../utils/modal'

export type FeedbackCategory = 'bug' | 'idea' | 'general' | 'praise'

export const FEEDBACK_MAX_MESSAGE = 2000
export const FEEDBACK_EMAIL_TO = 'george@georgebuilds.com'

export const feedbackCategories: { value: FeedbackCategory; label: string; subject: string }[] = [
  { value: 'bug', label: 'Bug', subject: '[Kino] Bug report' },
  { value: 'idea', label: 'Idea', subject: '[Kino] Feature idea' },
  { value: 'general', label: 'General', subject: '[Kino] General feedback' },
  { value: 'praise', label: 'Praise', subject: '[Kino] Praise' },
]

/** Allowlisted diagnostics, in the exact field order Go marshals them. */
export interface FeedbackDiagnostics {
  appVersion: string
  buildType: string
  os: string
  arch: string
  goVersion: string
  wailsVersion: string
  schemaVersion: number
  fileOpen: boolean
  theme: string
  routeName: string
}

const diagnosticKeys: (keyof FeedbackDiagnostics)[] = [
  'appVersion', 'buildType', 'os', 'arch', 'goVersion', 'wailsVersion',
  'schemaVersion', 'fileOpen', 'theme', 'routeName',
]

export interface FeedbackSubmissionPayload {
  category: FeedbackCategory
  message: string
  email: string
  includeDiagnostics: boolean
  theme: string
  routeName: string
}

export interface FeedbackApi {
  isConfigured(): Promise<boolean>
  collect(theme: string, routeName: string): Promise<FeedbackDiagnostics>
  submit(req: FeedbackSubmissionPayload): Promise<{ reference: string } | null>
  copyText(text: string): Promise<boolean>
  openUrl(url: string): void | Promise<void>
}

/**
 * Renders diagnostics exactly as the Go backend sends them
 * (two-space indented JSON, fixed key order, nothing beyond the allowlist).
 */
export function formatDiagnostics(d: FeedbackDiagnostics): string {
  const ordered: Record<string, unknown> = {}
  for (const key of diagnosticKeys) ordered[key] = d[key]
  return JSON.stringify(ordered, null, 2)
}

export function subjectFor(category: FeedbackCategory): string {
  return feedbackCategories.find(c => c.value === category)?.subject ?? '[Kino] Feedback'
}

export function formatReportText(opts: {
  category: FeedbackCategory
  message: string
  email?: string
  diagnostics?: string | null
}): string {
  const parts = [subjectFor(opts.category), '', opts.message.trim()]
  const email = opts.email?.trim()
  if (email) parts.push('', `Contact email (follow-up only): ${email}`)
  if (opts.diagnostics) parts.push('', 'Diagnostics (user-approved allowlist):', opts.diagnostics)
  return parts.join('\n')
}

export function buildMailtoUrl(subject: string, body: string): string {
  return `mailto:${FEEDBACK_EMAIL_TO}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`
}

export function useFeedbackForm(api: FeedbackApi, context: () => { theme: string; routeName: string }) {
  const category = ref<FeedbackCategory>('bug')
  const message = ref('')
  const email = ref('')
  const includeDiagnostics = ref(false)
  const configured = ref(false)

  const previewOpen = ref(false)
  const previewJson = ref<string | null>(null)
  const previewError = ref<string | null>(null)
  const previewLoading = ref(false)

  const sending = ref(false)
  const error = ref<string | null>(null)
  const reference = ref<string | null>(null)
  const notice = ref<string | null>(null)

  const messageLength = computed(() => message.value.length)
  const canSend = computed(
    () => configured.value && !sending.value && message.value.trim().length > 0
      && message.value.length <= FEEDBACK_MAX_MESSAGE,
  )

  async function init() {
    try {
      configured.value = await api.isConfigured()
    } catch {
      configured.value = false
    }
  }

  async function loadDiagnostics(): Promise<string | null> {
    previewLoading.value = true
    previewError.value = null
    try {
      const ctx = context()
      previewJson.value = formatDiagnostics(await api.collect(ctx.theme, ctx.routeName))
      return previewJson.value
    } catch {
      previewJson.value = null
      previewError.value = 'Diagnostics could not be loaded.'
      return null
    } finally {
      previewLoading.value = false
    }
  }

  async function togglePreview() {
    previewOpen.value = !previewOpen.value
    if (previewOpen.value) await loadDiagnostics()
  }

  async function diagnosticsForFallback(): Promise<string | null> {
    if (!includeDiagnostics.value) return null
    return previewJson.value ?? (await loadDiagnostics())
  }

  async function reportText(): Promise<string> {
    return formatReportText({
      category: category.value,
      message: message.value,
      email: email.value,
      diagnostics: await diagnosticsForFallback(),
    })
  }

  function resetDraft() {
    message.value = ''
    email.value = ''
    includeDiagnostics.value = false
    previewOpen.value = false
    previewJson.value = null
    previewError.value = null
  }

  async function submit(): Promise<boolean> {
    if (!canSend.value) return false
    sending.value = true
    error.value = null
    notice.value = null
    reference.value = null
    try {
      const ctx = context()
      const receipt = await api.submit({
        category: category.value,
        message: message.value,
        email: email.value,
        includeDiagnostics: includeDiagnostics.value,
        theme: ctx.theme,
        routeName: ctx.routeName,
      })
      if (!receipt?.reference) throw new Error('Kino could not confirm delivery of your feedback.')
      reference.value = receipt.reference
      resetDraft()
      return true
    } catch (err: unknown) {
      error.value = formatErrorMessage(err, 'Kino could not send your feedback. Your draft is still here.')
      return false
    } finally {
      sending.value = false
    }
  }

  async function copyReport(): Promise<boolean> {
    notice.value = null
    let ok = false
    try {
      ok = await api.copyText(await reportText())
    } catch {
      ok = false
    }
    notice.value = ok ? 'Report copied to the clipboard.' : 'The report could not be copied. Select the text and copy it manually.'
    return ok
  }

  async function openEmailDraft() {
    notice.value = null
    try {
      await api.openUrl(buildMailtoUrl(subjectFor(category.value), await reportText()))
    } catch {
      notice.value = 'Kino could not open an email draft. You can copy the report instead.'
    }
  }

  return {
    category, message, email, includeDiagnostics, configured,
    previewOpen, previewJson, previewError, previewLoading,
    sending, error, reference, notice, messageLength, canSend,
    init, togglePreview, submit, copyReport, openEmailDraft,
  }
}
