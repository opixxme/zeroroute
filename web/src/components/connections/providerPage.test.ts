import { describe, expect, test } from 'bun:test'
import { providerPage } from './providerPage'

describe('provider category pages', () => {
  test('bounds rendering and keeps every provider reachable in its existing order', () => {
    const catalog = Array.from({ length: 394 }, (_, id) => ({ id }))
    const visited: typeof catalog = []
    for (let number = 1; number <= 20; number++) {
      const page = providerPage(catalog, number)
      expect(page.items.length).toBeLessThanOrEqual(20)
      expect(page.total).toBe(394)
      expect(page.pageCount).toBe(20)
      visited.push(...page.items)
    }
    expect(visited).toEqual(catalog)
    expect(catalog.length).toBe(394)
  })

  test('search/status results stay bounded without losing the matches on later pages', () => {
    const matches = Array.from({ length: 82 }, (_, id) => ({ id })).filter(({ id }) => id % 2 === 0)
    expect(providerPage(matches, 1).items).toEqual(matches.slice(0, 20))
    expect(providerPage(matches, 2).items).toEqual(matches.slice(20, 40))
    expect(providerPage(matches, 3).items).toEqual(matches.slice(40))
    expect(providerPage(matches, 3).total).toBe(41)
  })

  test('clamps the page immediately when a refresh removes providers', () => {
    const rows = Array.from({ length: 21 }, (_, id) => id)
    expect(providerPage(rows, 20).page).toBe(2)
    expect(providerPage(rows.slice(0, 20), 2)).toEqual({
      page: 1, pageCount: 1, total: 20, items: rows.slice(0, 20),
    })
    expect(providerPage([], 9)).toEqual({ page: 1, pageCount: 1, total: 0, items: [] })
    expect(providerPage(rows, 0).page).toBe(1)
  })
})
