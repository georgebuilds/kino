'use strict'

const assert = require('node:assert/strict')
const { test, beforeEach, afterEach } = require('node:test')
const { main } = require('./relay.cjs')

const receiptId = '00000000-1234-4000-8000-000000000001'

function request(payload, { contentType = 'application/json', method = 'post', raw } = {}) {
  return {
    RESEND_API_KEY: 're_fixture',
    http: {
      method,
      headers: contentType === null ? {} : { 'content-type': contentType },
      body: raw !== undefined ? raw : JSON.stringify(payload),
    },
  }
}

function valid(overrides = {}) {
  return { category: 'bug', message: 'The budget page froze.', ...overrides }
}

let savedKey
const realFetch = globalThis.fetch

beforeEach(() => {
  savedKey = process.env.RESEND_API_KEY
  delete process.env.RESEND_API_KEY
  // Fail loudly if a test reaches the network without mocking fetch.
  globalThis.fetch = async () => {
    throw new Error('unexpected network call in relay test')
  }
})

afterEach(() => {
  globalThis.fetch = realFetch
  if (savedKey === undefined) delete process.env.RESEND_API_KEY
  else process.env.RESEND_API_KEY = savedKey
})

function mockFetch(t, responder) {
  const sent = []
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    sent.push({ url, options, body: JSON.parse(options.body) })
    return responder(sent.length)
  })
  return sent
}

test('answers OPTIONS with 204 and an empty body', async () => {
  const res = await main({ http: { method: 'OPTIONS' } })
  assert.equal(res.statusCode, 204)
  assert.equal(res.body, '')
  assert.equal(res.headers['Cache-Control'], 'no-store')
})

test('rejects other methods with 405 and an Allow header', async () => {
  for (const method of ['GET', 'put', 'DELETE']) {
    const res = await main(request(valid(), { method }))
    assert.equal(res.statusCode, 405)
    assert.deepEqual(res.body, { error: 'method_not_allowed' })
    assert.equal(res.headers.Allow, 'POST, OPTIONS')
    assert.equal(res.headers['Cache-Control'], 'no-store')
  }
  assert.equal((await main({})).statusCode, 405)
})

test('requires an application/json content type', async () => {
  assert.equal((await main(request(valid(), { contentType: 'text/plain' }))).statusCode, 415)
  assert.equal((await main(request(valid(), { contentType: null }))).statusCode, 415)
  const res = await main(request(valid(), { contentType: 'text/plain' }))
  assert.deepEqual(res.body, { error: 'expected_json' })
})

test('accepts a content type with parameters and mixed case', async t => {
  mockFetch(t, () => Response.json({ id: receiptId }))
  const res = await main(request(valid(), { contentType: 'Application/JSON; charset=utf-8' }))
  assert.equal(res.statusCode, 202)
})

test('rejects malformed, non-object and oversized bodies without delivering', async t => {
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  const cases = [
    request(null, { raw: '{not json' }),
    request(null, { raw: '[]' }),
    request(null, { raw: 'null' }),
    request(null, { raw: '"text"' }),
    { RESEND_API_KEY: 're_fixture', http: { method: 'POST', headers: { 'content-type': 'application/json' } } },
    request(valid({ message: 'x'.repeat(9000) })),
  ]
  for (const event of cases) {
    const res = await main(event)
    assert.equal(res.statusCode, 400)
    assert.deepEqual(res.body, { error: 'invalid_report' })
  }
  assert.equal(sent.length, 0)
})

test('rejects unknown keys', async t => {
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  for (const extra of [{ recipient: 'x@example.invalid' }, { to: 'x' }, { subject: 'x' }, { __proto__x: 1 }]) {
    assert.equal((await main(request(valid(extra)))).statusCode, 400)
  }
  assert.equal(sent.length, 0)
})

test('validates category, normalizing case and whitespace', async t => {
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  for (const category of [undefined, '', 'other', 'toString', '__proto__', 7, null]) {
    assert.equal((await main(request(valid({ category })))).statusCode, 400, String(category))
  }
  assert.equal(sent.length, 0)
  const res = await main(request(valid({ category: '  IDEA ' })))
  assert.equal(res.statusCode, 202)
  assert.equal(sent[0].body.subject, '[Kino] Feature idea')
  assert.deepEqual(sent[0].body.tags, [
    { name: 'project', value: 'kino' },
    { name: 'category', value: 'idea' },
  ])
})

test('maps every category to its subject line', async t => {
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  const expected = {
    bug: '[Kino] Bug report',
    idea: '[Kino] Feature idea',
    general: '[Kino] General feedback',
    praise: '[Kino] Praise',
  }
  for (const category of Object.keys(expected)) {
    await main(request(valid({ category })))
  }
  assert.deepEqual(sent.map(s => s.body.subject), Object.values(expected))
})

test('validates message presence and length after trimming', async t => {
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  for (const message of [undefined, '', '   ', 42, 'x'.repeat(2001)]) {
    assert.equal((await main(request(valid({ message })))).statusCode, 400)
  }
  assert.equal(sent.length, 0)
  assert.equal((await main(request(valid({ message: ` ${'x'.repeat(2000)} ` })))).statusCode, 202)
  assert.ok(sent[0].body.text.includes('x'.repeat(2000)))
})

test('validates optional email and sets reply_to only when present', async t => {
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  for (const email of ['not-an-email', 'a@b', 'a b@c.d', 'a@b.c\r\nBcc: x@y.z', 7, `${'a'.repeat(250)}@b.co`]) {
    assert.equal((await main(request(valid({ email })))).statusCode, 400, String(email))
  }
  assert.equal(sent.length, 0)

  for (const email of [undefined, null, '', '   ']) {
    assert.equal((await main(request(valid({ email })))).statusCode, 202)
  }
  assert.ok(sent.every(s => !('reply_to' in s.body)))
  assert.ok(sent.every(s => !s.body.text.includes('Contact email')))

  await main(request(valid({ email: '  user@example.com ' })))
  const last = sent.at(-1).body
  assert.equal(last.reply_to, 'user@example.com')
  assert.ok(last.text.includes('Contact email (follow-up only): user@example.com'))
})

test('validates optional diagnostics and appends them to the text body', async t => {
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  for (const diagnostics of [7, { os: 'linux' }, 'x'.repeat(1025)]) {
    assert.equal((await main(request(valid({ diagnostics })))).statusCode, 400)
  }
  assert.equal(sent.length, 0)

  for (const diagnostics of [undefined, null, '', '  ']) {
    assert.equal((await main(request(valid({ diagnostics })))).statusCode, 202)
  }
  assert.ok(sent.every(s => !s.body.text.includes('Diagnostics')))

  const diagnostics = '{"appVersion":"1.2.3","os":"linux"}'
  await main(request(valid({ diagnostics })))
  assert.equal(
    sent.at(-1).body.text,
    `Category: bug\n\nThe budget page froze.\n\nDiagnostics (user-approved allowlist):\n${diagnostics}`,
  )
})

test('decodes base64 bodies', async t => {
  mockFetch(t, () => Response.json({ id: receiptId }))
  const event = request(null, { raw: Buffer.from(JSON.stringify(valid())).toString('base64') })
  event.http.isBase64Encoded = true
  assert.equal((await main(event)).statusCode, 202)
})

test('returns 503 when the API key is missing or malformed', async t => {
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  for (const key of [undefined, '', 'sk_live', 42]) {
    const event = request(valid())
    event.RESEND_API_KEY = key
    const res = await main(event)
    assert.equal(res.statusCode, 503)
    assert.deepEqual(res.body, { error: 'unavailable' })
  }
  assert.equal(sent.length, 0)
})

test('prefers the RESEND_API_KEY environment variable', async t => {
  process.env.RESEND_API_KEY = 're_from_env'
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  const event = request(valid())
  delete event.RESEND_API_KEY
  assert.equal((await main(event)).statusCode, 202)
  assert.equal(sent[0].options.headers.Authorization, 'Bearer re_from_env')
})

test('sends a fixed plain-text email with safe fetch options', async t => {
  t.mock.method(Date, 'now', () => 36_000_000)
  const sent = mockFetch(t, () => Response.json({ id: receiptId }))
  const res = await main(request(valid()))
  assert.equal(res.statusCode, 202)
  assert.deepEqual(res.body, { reference: receiptId })
  assert.equal(res.headers['Cache-Control'], 'no-store')

  const { url, options, body } = sent[0]
  assert.equal(url, 'https://api.resend.com/emails')
  assert.equal(options.method, 'POST')
  assert.equal(options.redirect, 'error')
  assert.ok(options.signal instanceof AbortSignal)
  assert.equal(options.headers.Authorization, 'Bearer re_fixture')
  assert.equal(options.headers['Content-Type'], 'application/json')
  assert.equal(options.headers['Idempotency-Key'], 'kino-feedback-20')
  assert.equal(body.from, 'Kino Feedback <kino-feedback@mail.playpersona.app>')
  assert.deepEqual(body.to, ['george@georgebuilds.com'])
  assert.equal(body.text, 'Category: bug\n\nThe budget page froze.')
  assert.equal(body.html, undefined)
  assert.deepEqual(Object.keys(body).sort(), ['from', 'subject', 'tags', 'text', 'to'])
})

test('shares one provider slot per 30 minutes and maps 409 and 429 to busy', async t => {
  t.mock.method(Date, 'now', () => 36_000_000)
  const sent = mockFetch(t, n =>
    n === 1 ? Response.json({ id: receiptId }) : new Response('', { status: n === 2 ? 409 : 429 }),
  )
  const first = await main(request(valid()))
  const second = await main(request(valid({ message: 'Other fixture' })))
  const third = await main(request(valid({ message: 'Third fixture' })))
  assert.equal(first.statusCode, 202)
  for (const res of [second, third]) {
    assert.equal(res.statusCode, 429)
    assert.deepEqual(res.body, { error: 'busy' })
    assert.equal(res.headers['Retry-After'], '1800')
  }
  assert.equal(new Set(sent.map(s => s.options.headers['Idempotency-Key'])).size, 1)
})

test('Retry-After never drops below one second', async t => {
  t.mock.method(Date, 'now', () => 36_000_000 + 30 * 60 * 1000 - 1)
  mockFetch(t, () => new Response('', { status: 429 }))
  const res = await main(request(valid()))
  assert.equal(res.headers['Retry-After'], '1')
})

test('maps unconfirmed deliveries to 502', async t => {
  const responses = [
    () => new Response('', { status: 500 }),
    () => new Response('', { status: 401 }),
    () => Response.json({}),
    () => Response.json({ id: 'not-a-uuid' }),
    () => Response.json({ id: 42 }),
    () => new Response('not json', { status: 200 }),
    () => {
      throw new TypeError('network down')
    },
  ]
  for (const respond of responses) {
    t.mock.method(globalThis, 'fetch', async () => respond())
    const res = await main(request(valid()))
    assert.equal(res.statusCode, 502)
    assert.deepEqual(res.body, { error: 'delivery_unconfirmed' })
    t.mock.restoreAll()
  }
})
