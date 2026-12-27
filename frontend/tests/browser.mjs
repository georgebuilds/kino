import assert from 'node:assert/strict'
import { chromium } from 'playwright'

const url = process.argv[2]
const browser = await chromium.launch()
try {
  const context = await browser.newContext({
    viewport: { width: 1200, height: 900 },
    permissions: ['clipboard-read', 'clipboard-write'],
  })
  const page = await context.newPage()
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  page.on('console', message => {
    if (message.text().includes('Content Security Policy')) errors.push(message.text())
  })
  await page.goto(url)
  await page.getByRole('link', { name: 'Accounts' }).click()
  await page.getByText('Existing browser account', { exact: true }).waitFor()

  await page.getByRole('button', { name: 'Add account', exact: true }).click()
  const account = page.getByRole('dialog', { name: 'Add account' })
  await account.getByLabel('Account name').fill('Browser test checking')
  await account.getByLabel('Opening balance').fill('12.34')
  await account.getByRole('button', { name: 'Add account', exact: true }).click()
  await page.getByText('Browser test checking', { exact: true }).waitFor()
  await page.reload()
  await page.getByText('Browser test checking', { exact: true }).waitFor()
  await page.getByText('$12.34', { exact: true }).first().waitFor()

  await page.getByRole('link', { name: 'Settings' }).click()
  await page.getByRole('button', { name: 'Send feedback' }).click()
  const feedback = page.getByRole('dialog', { name: 'Send feedback' })
  await feedback.getByText('Sending is not available in this build.', { exact: false }).waitFor()
  assert.equal(await feedback.getByRole('button', { name: 'Send', exact: true }).count(), 0)
  await feedback.getByLabel('Message', { exact: true }).fill('Disposable browser fixture report.')
  await feedback.getByRole('button', { name: 'Preview exact JSON' }).click()
  const preview = feedback.locator('pre')
  await preview.waitFor()
  const diagnostics = JSON.parse(await preview.textContent())
  assert.equal(diagnostics.wailsVersion, 'v3.2.0')
  assert.equal(diagnostics.buildType, 'production')
  assert.equal(diagnostics.fileOpen, true)
  assert.equal(diagnostics.routeName, 'settings')
  assert.doesNotMatch(JSON.stringify(diagnostics), /Browser # fixture|Existing browser account/)
  await feedback.getByRole('button', { name: 'Copy report' }).click()
  await feedback.getByRole('status').filter({ hasText: 'Report copied' }).waitFor()
  const clipboard = await page.evaluate(() => navigator.clipboard.readText())
  assert.match(clipboard, /Disposable browser fixture report\./)
  assert.doesNotMatch(clipboard, /"schemaVersion"/)
  assert.deepEqual(errors, [])
} finally {
  await browser.close()
}
