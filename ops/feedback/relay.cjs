'use strict'

const slotLengthMs = 30 * 60 * 1000
const maxBodyBytes = 8 * 1024
const allowedKeys = new Set(['category', 'message', 'email', 'diagnostics'])
const categorySubjects = {
  bug: '[Kino] Bug report',
  idea: '[Kino] Feature idea',
  general: '[Kino] General feedback',
  praise: '[Kino] Praise',
}
const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
const headers = {
  'Cache-Control': 'no-store',
  'Content-Type': 'application/json',
}

function reply(statusCode, body, extraHeaders = {}) {
  return { statusCode, body, headers: { ...headers, ...extraHeaders } }
}

function parseReport(http) {
  if (typeof http.body !== 'string') return null
  const encoding = http.isBase64Encoded ? 'base64' : 'utf8'
  if (Buffer.byteLength(http.body, encoding) > maxBodyBytes) return null
  try {
    const json = Buffer.from(http.body, encoding).toString('utf8')
    const data = JSON.parse(json)
    if (!data || typeof data !== 'object' || Array.isArray(data)) return null
    if (Object.keys(data).some(key => !allowedKeys.has(key))) return null

    const category = typeof data.category === 'string' ? data.category.trim().toLowerCase() : ''
    if (!Object.prototype.hasOwnProperty.call(categorySubjects, category)) return null

    const message = typeof data.message === 'string' ? data.message.trim() : ''
    if (!message || message.length > 2000) return null

    let email
    if (data.email !== undefined && data.email !== null) {
      if (typeof data.email !== 'string') return null
      const trimmedEmail = data.email.trim()
      if (trimmedEmail.length > 0) {
        if (trimmedEmail.length > 254 || /[\r\n]/.test(trimmedEmail) || !emailPattern.test(trimmedEmail)) {
          return null
        }
        email = trimmedEmail
      }
    }

    let diagnostics
    if (data.diagnostics !== undefined && data.diagnostics !== null) {
      if (typeof data.diagnostics !== 'string' || data.diagnostics.length > 1024) return null
      if (data.diagnostics.trim().length > 0) diagnostics = data.diagnostics
    }

    return { category, message, email, diagnostics }
  } catch {
    return null
  }
}

function formatTextBody(report) {
  const parts = [`Category: ${report.category}`, '', report.message]
  if (report.email) {
    parts.push('', `Contact email (follow-up only): ${report.email}`)
  }
  if (report.diagnostics) {
    parts.push('', 'Diagnostics (user-approved allowlist):', report.diagnostics)
  }
  return parts.join('\n')
}

async function main(event) {
  const http = event?.http
  const method = http?.method?.toUpperCase()
  if (method === 'OPTIONS') return reply(204, '')
  if (method !== 'POST') return reply(405, { error: 'method_not_allowed' }, { Allow: 'POST, OPTIONS' })
  if (http.headers?.['content-type']?.split(';', 1)[0].trim().toLowerCase() !== 'application/json') {
    return reply(415, { error: 'expected_json' })
  }
  const report = parseReport(http)
  if (!report) return reply(400, { error: 'invalid_report' })

  const apiKey = process.env.RESEND_API_KEY || event.RESEND_API_KEY
  if (typeof apiKey !== 'string' || !apiKey.startsWith('re_')) return reply(503, { error: 'unavailable' })

  const slot = Math.floor(Date.now() / slotLengthMs)
  const payload = {
    from: 'Kino Feedback <kino-feedback@mail.playpersona.app>',
    to: ['george@georgebuilds.com'],
    subject: categorySubjects[report.category],
    text: formatTextBody(report),
    tags: [
      { name: 'project', value: 'kino' },
      { name: 'category', value: report.category },
    ],
  }
  if (report.email) {
    payload.reply_to = report.email
  }

  try {
    const response = await fetch('https://api.resend.com/emails', {
      method: 'POST',
      redirect: 'error',
      headers: {
        Authorization: `Bearer ${apiKey}`,
        'Content-Type': 'application/json',
        'Idempotency-Key': `kino-feedback-${slot}`,
      },
      body: JSON.stringify(payload),
      signal: AbortSignal.timeout(2500),
    })
    if (response.status === 409 || response.status === 429) {
      const retryAfter = Math.ceil(((slot + 1) * slotLengthMs - Date.now()) / 1000)
      return reply(429, { error: 'busy' }, { 'Retry-After': String(Math.max(1, retryAfter)) })
    }
    const result = response.ok ? await response.json() : null
    if (typeof result?.id !== 'string' || !/^[a-f0-9-]{36}$/i.test(result.id)) {
      return reply(502, { error: 'delivery_unconfirmed' })
    }
    return reply(202, { reference: result.id })
  } catch {
    return reply(502, { error: 'delivery_unconfirmed' })
  }
}

exports.main = main
