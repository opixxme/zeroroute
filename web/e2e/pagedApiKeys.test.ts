// ZRouterX — paged gateway-key regression coverage.
import { afterAll, beforeAll, describe, expect, test } from 'bun:test'
import { expect as browserExpect } from '@playwright/test'
import { startDashboard, type Dashboard } from './harness'

let app: Dashboard
let page: Dashboard['page']
let inventoryReads = 0
let createRequests = 0
let failNextPage = false
let bulkIds: string[] = []
let bulkPatch: Record<string, unknown> = {}
let releaseSlow: (() => void) | undefined
const pageQueries: URLSearchParams[] = []
const keys = Array.from({ length: 2000 }, (_, index) => ({
  id: `key-${index}`,
  name: `Key ${String(index).padStart(4, '0')}`,
  keyDisplay: `sk-fixture-${index}`,
  isActive: index % 2,
  usedCount: index,
  usedTokens: index * 50,
  createdAt: new Date(Date.UTC(2025, 0, 1) + index * 1000).toISOString(),
}))
const metrics = {
  total: keys.length,
  active: 1000,
  requests: keys.reduce((sum, key) => sum + key.usedCount, 0),
  tokens: keys.reduce((sum, key) => sum + key.usedTokens, 0),
  unused: 1,
}

beforeAll(async () => {
  app = await startDashboard(20477)
  page = app.page
  await page.route('**/api/keys**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    if (url.pathname === '/api/keys/bulk' && request.method() === 'PATCH') {
      const payload = request.postDataJSON()
      bulkIds = payload.ids
      bulkPatch = payload.patch
      await route.fulfill({ json: { updated: bulkIds, missing: [], failed: [] } })
      return
    }
    if (url.pathname !== '/api/keys') return route.continue()
    if (request.method() !== 'GET') {
      createRequests += 1
      return route.continue()
    }
    const query = url.searchParams
    if (!query.has('page')) {
      inventoryReads += 1
      await route.fulfill({ json: keys })
      return
    }
    pageQueries.push(new URLSearchParams(query))
    if (failNextPage) {
      failNextPage = false
      await route.fulfill({ status: 500, json: { error: 'fixture page failed' } })
      return
    }
    const search = query.get('search')?.toLowerCase() ?? ''
    if (search === 'key 1991') {
      const gate = Promise.withResolvers<void>()
      releaseSlow = gate.resolve
      await gate.promise
    }
    const matches = keys.filter((key) => {
      if (!`${key.name} ${key.keyDisplay}`.toLowerCase().includes(search)) return false
      if (query.get('active') === 'forward' && key.isActive !== 1) return false
      if (query.get('active') === 'reverse' && key.isActive === 1) return false
      if (query.get('tokens') === 'forward' && key.usedTokens === 0) return false
      if (query.get('tokens') === 'reverse' && key.usedTokens > 0) return false
      if (query.get('unused') === 'forward' && key.usedCount > 0) return false
      if (query.get('unused') === 'reverse' && key.usedCount === 0) return false
      return true
    })
    const requests = query.get('requests')
    const tokens = query.get('tokens')
    if (requests !== 'off') matches.sort((a, b) => (a.usedCount - b.usedCount) * (requests === 'forward' ? -1 : 1))
    else if (tokens !== 'off') matches.sort((a, b) => (a.usedTokens - b.usedTokens) * (tokens === 'forward' ? -1 : 1))
    else if (query.get('sort') === 'name') matches.sort((a, b) => a.name.localeCompare(b.name))
    else if (query.get('sort') === 'requests') matches.sort((a, b) => b.usedCount - a.usedCount)
    else matches.sort((a, b) => b.createdAt.localeCompare(a.createdAt))
    const requestedPage = Number(query.get('page'))
    const pageSize = Number(query.get('pageSize'))
    const response = {
      keys: matches.slice((requestedPage - 1) * pageSize, requestedPage * pageSize),
      pagination: { page: requestedPage, pageSize, total: matches.length, totalPages: Math.ceil(matches.length / pageSize) },
      metrics,
    }
    await route.fulfill({ json: response }).catch(() => {}) // Obsolete searches are deliberately aborted.
  })
  await page.goto(`${app.baseURL}/dashboard/keys`)
  await page.getByText('Page 1 of 40 · 2000 keys', { exact: true }).waitFor()
}, 60_000)

afterAll(async () => {
  releaseSlow?.()
  await app?.stop()
})

async function resetView() {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(`${app.baseURL}/dashboard/keys`)
  await page.getByText('Page 1 of 40 · 2000 keys', { exact: true }).waitFor()
}

describe('paged key inventory', () => {
  test('both layouts mount only a page and metrics describe the whole inventory', async () => {
    expect(await page.locator('tbody tr').count()).toBe(50)
    expect(await page.locator('ul.md\\:hidden > li').count()).toBe(50)
    await browserExpect(page.getByRole('button', { name: /^Active/ })).toContainText('1000')
    await browserExpect(page.getByRole('button', { name: /^Requests/ })).toContainText(metrics.requests.toLocaleString())
    await page.setViewportSize({ width: 390, height: 844 })
    expect(await page.locator('tbody tr').count()).toBe(50)
    expect(await page.locator('ul.md\\:hidden > li').count()).toBe(50)
    expect(inventoryReads).toBe(0)
    expect(pageQueries.every((query) => query.get('pageSize') === '50')).toBe(true)
  })

  test('search, sorting and pills operate beyond the first page', async () => {
    await resetView()
    await page.getByRole('textbox', { name: 'Search keys', exact: true }).fill('Key 0000')
    await page.getByText('Page 1 of 1 · 1 key', { exact: true }).waitFor()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 0000')
    await browserExpect(page.getByRole('button', { name: /^Active/ })).toContainText('1000')
    await page.getByRole('button', { name: 'Clear', exact: true }).click()
    await page.getByText('Page 1 of 40 · 2000 keys', { exact: true }).waitFor()
    await page.getByLabel('Sort keys').selectOption('name')
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 0000')
    await page.getByRole('button', { name: /^Requests/ }).click()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 1999')
    await page.getByRole('button', { name: /^Requests/ }).click()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 0000')
    await page.getByRole('button', { name: /^Requests/ }).click()
    await page.getByRole('button', { name: /^Active/ }).click()
    await page.getByText('Page 1 of 20 · 1000 keys', { exact: true }).waitFor()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 0001')
    await page.getByRole('button', { name: /^Active/ }).click()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 0000')
    await page.getByRole('button', { name: 'Clear', exact: true }).click()
    await page.getByRole('button', { name: /^Tokens/ }).click()
    await page.getByText('Page 1 of 40 · 1999 keys', { exact: true }).waitFor()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 1999')
    await page.getByRole('button', { name: /^Tokens/ }).click()
    await page.getByText('Page 1 of 1 · 1 key', { exact: true }).waitFor()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 0000')
    await page.getByRole('button', { name: 'Clear', exact: true }).click()
    await page.getByRole('button', { name: /^Unused/ }).click()
    await page.getByText('Page 1 of 1 · 1 key', { exact: true }).waitFor()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 0000')
    await page.getByRole('button', { name: /^Unused/ }).click()
    await page.getByText('Page 1 of 40 · 1999 keys', { exact: true }).waitFor()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 0001')
    expect(inventoryReads).toBe(0)
  }, 30_000)

  test('selection survives pages and explicit select-all bulk edits every key', async () => {
    await resetView()
    await page.getByLabel('Sort keys').selectOption('name')
    await page.getByRole('checkbox', { name: 'Select Key 0000', exact: true }).check()
    await page.getByRole('button', { name: 'Next page' }).click()
    await page.getByText('Page 2 of 40 · 2000 keys', { exact: true }).waitFor()
    await page.getByRole('checkbox', { name: 'Select Key 0050', exact: true }).check()
    await page.getByText('2 selected', { exact: true }).waitFor()
    await page.getByRole('button', { name: 'Previous page' }).click()
    await browserExpect(page.getByRole('checkbox', { name: 'Select Key 0000', exact: true })).toBeChecked()
    await page.getByRole('button', { name: /Select all.*2000/ }).click()
    await page.getByText('2000 selected', { exact: true }).waitFor()
    expect(inventoryReads).toBe(1)
    const editButton = page.getByRole('button', { name: /Edit$/ })
    await browserExpect(editButton).toBeEnabled()
    await editButton.click()
    await page.getByLabel('Token quota', { exact: true }).fill('123')
    const refresh = page.waitForRequest((request) => request.method() === 'GET' && new URL(request.url()).pathname === '/api/keys' && new URL(request.url()).searchParams.has('page'), { timeout: 5_000 })
    await page.getByRole('button', { name: 'Apply', exact: true }).click()
    await page.getByRole('heading', { name: 'Edit 2000 keys', exact: true }).waitFor({ state: 'hidden' })
    expect(bulkIds).toHaveLength(2000)
    expect(bulkPatch.tokenQuota).toBe(123)
    await refresh
    expect(new Set(bulkIds).size).toBe(2000)
    expect(bulkIds).toContain('key-1999')
    expect(await page.locator('tbody tr').count()).toBeLessThanOrEqual(50)
  }, 30_000)

  test('header select-all selects every filtered match, not merely its page', async () => {
    await resetView()
    await page.getByRole('button', { name: /^Active/ }).click()
    await page.getByText('Page 1 of 20 · 1000 keys', { exact: true }).waitFor()
    await page.getByRole('checkbox', { name: 'Select all keys', exact: true }).check()
    await page.getByText('1000 selected', { exact: true }).waitFor()
    await page.getByRole('button', { name: 'Next page' }).click()
    await page.getByText('Page 2 of 20 · 1000 keys', { exact: true }).waitFor()
    await browserExpect(page.getByRole('checkbox', { name: 'Select all keys', exact: true })).toBeChecked()
    const editButton = page.getByRole('button', { name: /Edit$/ })
    await browserExpect(editButton).toBeEnabled()
    await editButton.click()
    await page.getByLabel('Token quota', { exact: true }).fill('456')
    await page.getByRole('button', { name: 'Apply', exact: true }).click()
    await page.getByRole('heading', { name: 'Edit 1000 keys', exact: true }).waitFor({ state: 'hidden' })
    expect(bulkIds.length).toBe(1000)
    expect(bulkIds.every((id) => Number(id.slice(4)) % 2 === 1)).toBe(true)
  }, 30_000)

  test('obsolete searches cannot replace the newest results', async () => {
    await resetView()
    const slowRequest = page.waitForRequest((request) => new URL(request.url()).searchParams.get('search') === 'Key 1991')
    await page.getByRole('textbox', { name: 'Search keys', exact: true }).fill('Key 1991')
    await slowRequest
    await page.getByRole('textbox', { name: 'Search keys', exact: true }).fill('Key 1992')
    await page.getByText('Page 1 of 1 · 1 key', { exact: true }).waitFor()
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 1992')
    releaseSlow?.()
    releaseSlow = undefined
    await browserExpect(page.locator('tbody tr').first()).toContainText('Key 1992')
  })

  test('failed page loads expose retry instead of stale rows', async () => {
    await resetView()
    failNextPage = true
    await page.getByRole('button', { name: 'Next page' }).click()
    await page.getByRole('button', { name: 'Retry', exact: true }).waitFor()
    expect(await page.locator('tbody tr').count()).toBe(0)
    await page.getByRole('button', { name: 'Retry', exact: true }).click()
    await page.getByText('Page 2 of 40 · 2000 keys', { exact: true }).waitFor()
    expect(await page.locator('tbody tr').count()).toBe(50)
  })

  test('bulk-create validates off-page duplicate names only on explicit submit', async () => {
    await resetView()
    const readsBefore = inventoryReads
    await page.getByRole('button', { name: 'Create Key', exact: true }).click()
    const dialog = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: 'Create API Key', exact: true }) })
    await dialog.waitFor()
    await dialog.getByRole('button', { name: 'Bulk', exact: true }).click()
    await dialog.locator('#bulk-keys-input').fill('Key 0000')
    // Filling the textarea updates the preview and moves the submit button.
    // Wait for the planned batch before relying on click's stability checks.
    await browserExpect(dialog.getByText('1 key will be created', { exact: true })).toBeVisible()
    const submit = dialog.getByRole('button', { name: 'Create keys', exact: true })
    await browserExpect(submit).toBeEnabled()
    expect(inventoryReads).toBe(readsBefore)
    await submit.click()
    await browserExpect(submit).toBeDisabled()
    await browserExpect(dialog).toContainText('already the name of an existing key')
    expect(inventoryReads).toBe(readsBefore + 1)
    expect(createRequests).toBe(0)
    await dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
    await dialog.waitFor({ state: 'hidden' })
  }, 30_000)
})
