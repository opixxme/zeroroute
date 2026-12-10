// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
/**
 * Usage page: section switches reuse the dashboard payload, and summary-backed
 * topology never downloads the full credential inventory in the background.
 *
 * These costs are invisible in a static build: the rendered page can look the
 * same while section switches re-read a large dashboard payload or background
 * refreshes download every connection. Count network requests in Chromium.
 *
 * The assertions are request counts, because the cost is the request: the
 * rendered page is identical either way.
 */

import { afterAll, beforeAll, describe, expect, test } from 'bun:test'
import type { Dashboard } from './harness'

import { startDashboard } from './harness'

const SLOW = 20_000

/** One provider, one model, so the Details panels have something to draw. */
const DASHBOARD_FIXTURE = {
  daily: [
    { date: '2026-10-27', requests: 4, tokens: 800, cost: 0.004 },
    { date: '2026-10-29', requests: 6, tokens: 1200, cost: 0.006 },
  ],
  nodes: [],
  models: [],
  lifetime: {
    totalRequests: 10,
    totalTokens: 2000,
    peakTokens: 1200,
    peakDate: '2026-10-29',
    currentStreak: 2,
    longestStreak: 2,
    topModel: null,
    cacheHitRate: null,
  },
}

let app: Dashboard

beforeAll(async () => {
  app = await startDashboard(20437)
  await app.page.route('**/api/usage/dashboard', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify(DASHBOARD_FIXTURE),
    }),
  )
  await app.page.route('**/api/usage/request-details**', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ details: [], total: 0, limit: 20, offset: 0 }),
    }),
  )
  // Both Details panels start collapsed and the arrangement hides them by
  // default; the test needs them drawn, because the payload is only read while
  // one of its cards is on screen.
  await app.page.addInitScript(() => {
    localStorage.setItem('detailsExpandedByDefault', '1')
    localStorage.setItem('usagePanelLayout', JSON.stringify({ hidden: [], order: {} }))
  })
}, 60_000)

afterAll(async () => {
  await app?.stop()
})

/** Switches the Usage page to one of its four sections. */
async function openSection(label: string): Promise<void> {
  const page = app.page
  await page.getByRole('button', { name: /^(Overview|Details|Cache Analytics|Compression Analytics)$/ })
    .and(page.locator('[aria-haspopup="listbox"]')).click()
  await page.getByRole('listbox', { name: 'Usage section', exact: true })
    .getByRole('option', { name: label, exact: true }).click()
}

describe('usage page request economy', () => {
  test(
    'switching sections re-reads the dashboard once, not once per visit',
    async () => {
      const page = app.page
      await page.goto(`${app.baseURL}/dashboard/usage`)
      await page.getByText('Usage & Analytics').waitFor({ timeout: SLOW })

      const reads: string[] = []
      page.on('request', (req) => {
        if (req.url().includes('/api/usage/dashboard')) reads.push(req.url())
      })

      // Five switches, three of which land on Details. The first is a genuine
      // read; the rest are served from the module cache because the payload
      // cannot have changed and the TTL has not elapsed.
      for (const section of ['Details', 'Overview', 'Details', 'Cache Analytics', 'Details']) {
        await openSection(section)
        await page.waitForTimeout(900)
      }

      expect(reads.length).toBe(1)
    },
    SLOW,
  )

  test(
    'background topology refreshes use summaries, never full connection inventory',
    async () => {
      const page = app.page
      await page.goto(`${app.baseURL}/dashboard/usage`)
      await page.getByText('Usage & Analytics').waitFor({ timeout: SLOW })

      const polls: string[] = []
      const summaries: string[] = []
      const nodes: string[] = []
      page.on('request', (req) => {
        const path = new URL(req.url()).pathname
        if (path === '/api/connections' || path.startsWith('/api/connections/')) {
          if (path === '/api/connections/summary') summaries.push(path)
          else polls.push(path)
        }
        if (path === '/api/provider-nodes') nodes.push(path)
      })

      // Two ten-second ticks. Usage topology consumes compact summaries and
      // provider metadata, not account rows. Keep those bounded refreshes while
      // rejecting full inventory and paged account reads alike.
      await page.waitForTimeout(23_000)

      expect(polls).toEqual([])
      expect(summaries.length).toBeLessThanOrEqual(2)
      expect(nodes.length).toBeLessThanOrEqual(2)
    },
    40_000,
  )
})
