// ZeroRoute — https://github.com/opixxme/zeroroute
import { afterAll, beforeAll, expect, test } from 'bun:test'
import { startDashboard, type Dashboard } from './harness'

const SLOW = 20_000
let app: Dashboard
let activeRequests: { provider: string; model: string; count: number }[] = []

beforeAll(async () => {
  app = await startDashboard(20461)
  await app.page.route('**/api/usage/stats?**', (route) => route.fulfill({
    json: { activeRequests, recentRequests: [], byProvider: {} },
  }))
  await app.page.route('**/api/usage/stream**', (route) => route.fulfill({
    contentType: 'text/event-stream',
    body: `data: ${JSON.stringify({ activeRequests })}\n\n`,
  }))
}, SLOW)

afterAll(async () => {
  await app?.stop()
})

for (const width of [1440, 390]) {
  test(`empty Usage map has an unframed logo and a separate message at ${width}px`, async () => {
    activeRequests = []
    const page = app.page
    await page.setViewportSize({ width, height: 900 })
    await page.goto(`${app.baseURL}/dashboard/usage`)
    const map = page.getByRole('region', { name: 'Provider topology map' })
    const logo = map.getByRole('img', { name: 'ZeroRoute', exact: true })
    const message = map.getByText('No providers connected', { exact: true })
    await message.waitFor()

    for (let step = 0; step < 3; step++) {
      const imageBox = await logo.boundingBox()
      const messageBox = await message.boundingBox()
      expect(imageBox).not.toBeNull()
      expect(messageBox).not.toBeNull()
      expect(messageBox!.y).toBeGreaterThan(imageBox!.y + imageBox!.height)
      await map.getByRole('button', { name: 'Zoom In', exact: true }).click()
    }

    const frame = await logo.evaluate((image) => {
      const wrapper = image.parentElement
      if (!wrapper) throw new Error('gateway icon wrapper is missing')
      const css = getComputedStyle(wrapper)
      const box = wrapper.getBoundingClientRect()
      return { border: css.borderTopWidth, background: css.backgroundColor, shadow: css.boxShadow, ratio: box.width / box.height }
    })
    expect(frame).toEqual({ border: '0px', background: 'rgba(0, 0, 0, 0)', shadow: 'none', ratio: 1 })
    // The accessible name/tooltip identifies the gateway without a second wordmark.
    expect(await map.innerText()).not.toContain('ZeroRoute')
    expect(await logo.evaluate((image) => (image as HTMLImageElement).naturalWidth)).toBeGreaterThan(0)
  }, SLOW)
}

test('active Usage paths attach to the icon in all four directions without restoring a card', async () => {
  activeRequests = ['deepseek', 'openai', 'gemini', 'anthropic'].map((provider) => ({ provider, model: 'fixture', count: 1 }))
  const page = app.page
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(`${app.baseURL}/dashboard/usage`)
  const map = page.getByRole('region', { name: 'Provider topology map' })
  await map.getByText('4', { exact: true }).waitFor()
  expect(await map.getByText('No providers connected', { exact: true }).count()).toBe(0)
  const logo = map.getByRole('img', { name: 'ZeroRoute', exact: true })
  expect(await logo.evaluate((image) => getComputedStyle(image.parentElement!).borderTopWidth)).toBe('0px')
  const boundaries = await map.locator('svg path[d]').evaluateAll((paths) => paths.map((node) => {
    const path = node as SVGPathElement
    const start = path.getPointAtLength(0)
    const end = path.getPointAtLength(path.getTotalLength())
    const gateway = Math.hypot(start.x, start.y) < Math.hypot(end.x, end.y) ? start : end
    return { x: gateway.x, y: gateway.y }
  }))
  expect([...new Set(boundaries.map(({ x, y }) => `${x},${y}`))].sort()).toEqual(['-32,0', '0,-32', '0,32', '32,0'])
}, SLOW)
