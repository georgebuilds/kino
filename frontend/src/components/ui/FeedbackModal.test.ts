import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'

vi.mock('../../../bindings/kino/app', () => ({
  IsFeedbackConfigured: vi.fn(),
  CollectFeedbackDiagnostics: vi.fn(),
  SubmitFeedback: vi.fn(),
}))
vi.mock('@wailsio/runtime', () => ({
  Browser: { OpenURL: vi.fn() },
  Clipboard: { SetText: vi.fn() },
  System: { IsDesktop: vi.fn() },
}))

import FeedbackModal from './FeedbackModal.vue'
import {
  buildMailtoUrl,
  formatDiagnostics,
  formatReportText,
  subjectFor,
  useFeedbackForm,
  type FeedbackApi,
  type FeedbackDiagnostics,
} from './useFeedbackForm'

const diagnostics: FeedbackDiagnostics = {
  appVersion: '1.2.3',
  buildType: 'production',
  os: 'darwin',
  arch: 'arm64',
  goVersion: 'go1.26.0',
  wailsVersion: 'v3.2.0',
  schemaVersion: 2,
  fileOpen: true,
  theme: 'dark',
  routeName: 'settings',
}

const goPrettyJson = `{
  "appVersion": "1.2.3",
  "buildType": "production",
  "os": "darwin",
  "arch": "arm64",
  "goVersion": "go1.26.0",
  "wailsVersion": "v3.2.0",
  "schemaVersion": 2,
  "fileOpen": true,
  "theme": "dark",
  "routeName": "settings"
}`

function makeApi(overrides: Partial<FeedbackApi> = {}): FeedbackApi {
  return {
    isConfigured: vi.fn().mockResolvedValue(true),
    collect: vi.fn().mockResolvedValue(diagnostics),
    submit: vi.fn().mockResolvedValue({ reference: '00000000-1234-4000-8000-000000000001' }),
    copyText: vi.fn().mockResolvedValue(true),
    openUrl: vi.fn(),
    ...overrides,
  }
}

const context = () => ({ theme: 'dark', routeName: 'settings' })

async function renderModal(api: FeedbackApi = makeApi()): Promise<string> {
  const app = createSSRApp(FeedbackModal, { theme: 'dark', routeName: 'settings', api })
  const ctx: { teleports?: Record<string, string> } = {}
  await renderToString(app, ctx)
  return ctx.teleports?.body ?? ''
}

describe('formatting helpers', () => {
  it('renders diagnostics byte-identical to the Go backend JSON', () => {
    expect(formatDiagnostics(diagnostics)).toBe(goPrettyJson)
  })

  it('drops any field outside the allowlist and keeps Go key order', () => {
    const { routeName, ...rest } = diagnostics
    const polluted = {
      routeName,
      ...rest,
      filePath: '/home/george/money.kino',
      accountName: 'Checking 4111',
    } as unknown as FeedbackDiagnostics
    const out = formatDiagnostics(polluted)
    expect(out).toBe(goPrettyJson)
    expect(out).not.toContain('money.kino')
    expect(out).not.toContain('4111')
  })

  it('maps categories to the relay subject lines', () => {
    expect(subjectFor('bug')).toBe('[Kino] Bug report')
    expect(subjectFor('idea')).toBe('[Kino] Feature idea')
    expect(subjectFor('general')).toBe('[Kino] General feedback')
    expect(subjectFor('praise')).toBe('[Kino] Praise')
  })

  it('formats the report text with optional email and diagnostics', () => {
    expect(formatReportText({ category: 'bug', message: '  Broken  ' })).toBe('[Kino] Bug report\n\nBroken')
    expect(
      formatReportText({ category: 'idea', message: 'More', email: ' me@example.com ', diagnostics: '{}' }),
    ).toBe(
      '[Kino] Feature idea\n\nMore\n\nContact email (follow-up only): me@example.com\n\nDiagnostics (user-approved allowlist):\n{}',
    )
  })

  it('builds an encoded mailto URL to the triage inbox', () => {
    const url = buildMailtoUrl('[Kino] Bug report', 'Line 1\nA & B?')
    expect(url).toBe(
      'mailto:george@georgebuilds.com?subject=%5BKino%5D%20Bug%20report&body=Line%201%0AA%20%26%20B%3F',
    )
  })
})

describe('useFeedbackForm', () => {
  let api: FeedbackApi

  beforeEach(() => {
    api = makeApi()
  })

  it('starts with Bug selected, diagnostics unchecked and nothing to send', async () => {
    const form = useFeedbackForm(api, context)
    expect(form.category.value).toBe('bug')
    expect(form.includeDiagnostics.value).toBe(false)
    expect(form.configured.value).toBe(false)
    await form.init()
    expect(form.configured.value).toBe(true)
    expect(form.canSend.value).toBe(false)
    form.message.value = '   '
    expect(form.canSend.value).toBe(false)
    form.message.value = 'Hello'
    expect(form.canSend.value).toBe(true)
    expect(form.messageLength.value).toBe(5)
  })

  it('treats a failing configuration check as unconfigured', async () => {
    const form = useFeedbackForm(makeApi({ isConfigured: vi.fn().mockRejectedValue(new Error('x')) }), context)
    await form.init()
    form.message.value = 'Hello'
    expect(form.configured.value).toBe(false)
    expect(form.canSend.value).toBe(false)
    expect(await form.submit()).toBe(false)
    expect(api.submit).not.toHaveBeenCalled()
  })

  it('previews the exact diagnostics JSON from Go with the current theme and route', async () => {
    const form = useFeedbackForm(api, context)
    await form.togglePreview()
    expect(api.collect).toHaveBeenCalledWith('dark', 'settings')
    expect(form.previewOpen.value).toBe(true)
    expect(form.previewJson.value).toBe(goPrettyJson)
    await form.togglePreview()
    expect(form.previewOpen.value).toBe(false)
  })

  it('reports a preview failure without exposing the raw error', async () => {
    const form = useFeedbackForm(
      makeApi({ collect: vi.fn().mockRejectedValue(new Error('open /home/george/x.kino: denied')) }),
      context,
    )
    await form.togglePreview()
    expect(form.previewJson.value).toBeNull()
    expect(form.previewError.value).toBe('Diagnostics could not be loaded.')
  })

  it('submits the draft, shows the reference and clears the draft', async () => {
    const form = useFeedbackForm(api, context)
    await form.init()
    form.category.value = 'idea'
    form.message.value = 'Add envelopes'
    form.email.value = 'me@example.com'
    form.includeDiagnostics.value = true
    await form.togglePreview()

    expect(await form.submit()).toBe(true)
    expect(api.submit).toHaveBeenCalledWith({
      category: 'idea',
      message: 'Add envelopes',
      email: 'me@example.com',
      includeDiagnostics: true,
      theme: 'dark',
      routeName: 'settings',
    })
    expect(form.reference.value).toBe('00000000-1234-4000-8000-000000000001')
    expect(form.message.value).toBe('')
    expect(form.email.value).toBe('')
    expect(form.includeDiagnostics.value).toBe(false)
    expect(form.previewOpen.value).toBe(false)
    expect(form.previewJson.value).toBeNull()
    expect(form.error.value).toBeNull()
    expect(form.sending.value).toBe(false)
  })

  it('keeps the draft and shows the backend message when sending fails', async () => {
    const busy = 'The feedback service is busy right now. Try again in a little while, or use Copy report or Open email draft.'
    const form = useFeedbackForm(makeApi({ submit: vi.fn().mockRejectedValue(busy) }), context)
    await form.init()
    form.message.value = 'Still here'
    form.email.value = 'me@example.com'
    expect(await form.submit()).toBe(false)
    expect(form.error.value).toBe(busy)
    expect(form.message.value).toBe('Still here')
    expect(form.email.value).toBe('me@example.com')
    expect(form.reference.value).toBeNull()
  })

  it('treats a receipt without a reference as a failure', async () => {
    const form = useFeedbackForm(makeApi({ submit: vi.fn().mockResolvedValue(null) }), context)
    await form.init()
    form.message.value = 'Hello'
    expect(await form.submit()).toBe(false)
    expect(form.error.value).toContain('could not confirm delivery')
    expect(form.message.value).toBe('Hello')
  })

  it('copies the report without diagnostics unless opted in', async () => {
    const form = useFeedbackForm(api, context)
    form.message.value = 'Copy me'
    expect(await form.copyReport()).toBe(true)
    expect(api.copyText).toHaveBeenCalledWith('[Kino] Bug report\n\nCopy me')
    expect(api.collect).not.toHaveBeenCalled()
    expect(form.notice.value).toBe('Report copied to the clipboard.')
  })

  it('copies opted-in diagnostics, loading them when not previewed yet', async () => {
    const form = useFeedbackForm(api, context)
    form.message.value = 'Copy me'
    form.includeDiagnostics.value = true
    await form.copyReport()
    expect(api.collect).toHaveBeenCalledTimes(1)
    expect(api.copyText).toHaveBeenCalledWith(
      `[Kino] Bug report\n\nCopy me\n\nDiagnostics (user-approved allowlist):\n${goPrettyJson}`,
    )
  })

  it('reports a clipboard failure', async () => {
    const form = useFeedbackForm(makeApi({ copyText: vi.fn().mockRejectedValue(new Error('denied')) }), context)
    form.message.value = 'Copy me'
    expect(await form.copyReport()).toBe(false)
    expect(form.notice.value).toContain('could not be copied')
  })

  it('opens a mailto draft with the category subject and report body', async () => {
    const form = useFeedbackForm(api, context)
    form.category.value = 'praise'
    form.message.value = 'Love it'
    form.email.value = 'me@example.com'
    await form.openEmailDraft()
    expect(api.openUrl).toHaveBeenCalledWith(
      buildMailtoUrl('[Kino] Praise', '[Kino] Praise\n\nLove it\n\nContact email (follow-up only): me@example.com'),
    )
  })

  it('works as a fallback even when sending is not configured', async () => {
    const form = useFeedbackForm(makeApi({ isConfigured: vi.fn().mockResolvedValue(false) }), context)
    await form.init()
    form.message.value = 'Offline build'
    expect(form.canSend.value).toBe(false)
    await form.openEmailDraft()
    expect(await form.copyReport()).toBe(true)
  })

  it('keeps the draft when the desktop browser call rejects', async () => {
    const form = useFeedbackForm(makeApi({ openUrl: vi.fn().mockRejectedValue(new Error('no mail handler')) }), context)
    form.message.value = 'Keep this draft'
    await form.openEmailDraft()
    expect(form.notice.value).toContain('could not open an email draft')
    expect(form.message.value).toBe('Keep this draft')
  })
})

describe('FeedbackModal markup', () => {
  it('renders an accessible dialog with the privacy guardrails', async () => {
    const html = await renderModal()
    expect(html).toContain('role="dialog"')
    expect(html).toContain('aria-modal="true"')
    expect(html).toContain('Send feedback')
    for (const label of ['Bug', 'Idea', 'General', 'Praise']) {
      expect(html).toContain(`>${label}</button>`)
    }
    expect(html).toMatch(/aria-checked="true"[^>]*>\s*Bug/)
    expect(html).toContain(
      'Do not include bank account numbers, balances, transaction payees, passwords, or file paths.',
    )
    expect(html).toContain('maxlength="2000"')
    expect(html).toContain('0 / 2000')
    expect(html).toContain('Include basic app diagnostics')
    expect(html).toContain('Preview exact JSON')
    expect(html).toContain('Your email')
    expect(html).toContain('(optional, used only to reply about this report)')
    expect(html).toContain('type="email"')
    expect(html).toContain('Sent privately to George Builds triage via HTTPS.')
    expect(html).toContain('is not used for marketing')
    expect(html).toContain('Copy report')
    expect(html).toContain('Open email draft')
  })

  it('places the warning directly above the message field', async () => {
    const html = await renderModal()
    const warning = html.indexOf('Do not include bank account numbers')
    const message = html.indexOf('id="feedback-message"')
    const category = html.indexOf('Category')
    expect(warning).toBeGreaterThan(category)
    expect(warning).toBeLessThan(message)
  })

  it('leaves the diagnostics checkbox unchecked by default', async () => {
    const html = await renderModal()
    const checkbox = html.match(/<input[^>]*type="checkbox"[^>]*>/)?.[0] ?? ''
    expect(checkbox).not.toBe('')
    expect(checkbox).not.toContain('checked')
  })

  it('lists everything that is never included', async () => {
    const html = await renderModal()
    for (const item of [
      'Your .kino file path',
      'Home directory or Proton Drive email',
      'Accounts and balances',
      'Transactions and payees',
      'Categories and budgets',
      'OFX or CSV files',
      'Raw import errors',
    ]) {
      expect(html).toContain(item)
    }
  })

  it('hides Send and explains the fallbacks before the build is confirmed configured', async () => {
    const html = await renderModal(makeApi({ isConfigured: vi.fn().mockResolvedValue(false) }))
    expect(html).not.toContain('type="submit"')
    expect(html).toContain('Sending is not available in this build. Copy report and Open email draft still work.')
  })
})
