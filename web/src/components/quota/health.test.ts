// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, it } from 'bun:test'
import {
  cooldownRemainingMs,
  formatCooldown,
  healthCounts,
  healthEntryTitle,
} from './health'
import type { AccountHealth as ApiAccountHealth } from '../../api/client'

const health = (outcomes: string[]): ApiAccountHealth => ({
  entries: outcomes.map((o, i) => ({ t: 1700000000 + i * 60, o: o as 'success' | 'retry' | 'failure' })),
  success: outcomes.filter((o) => o === 'success').length,
  retry: outcomes.filter((o) => o === 'retry').length,
  failure: outcomes.filter((o) => o === 'failure').length,
  updatedAt: 1700000000,
})

describe('healthCounts', () => {
  it('counts the stored window from its entries', () => {
    expect(healthCounts(health(['success', 'failure', 'retry', 'success', 'failure']))).toEqual({
      success: 2,
      retry: 1,
      failure: 2,
      total: 5,
    })
  })

  it('returns zeros for missing health', () => {
    expect(healthCounts(null)).toEqual({ success: 0, retry: 0, failure: 0, total: 0 })
    expect(healthCounts(undefined)).toEqual({ success: 0, retry: 0, failure: 0, total: 0 })
  })

  it('ignores entries with an unknown outcome', () => {
    const h = health(['success'])
    h.entries.push({ t: 1, o: 'bogus' as never })
    expect(healthCounts(h)).toEqual({ success: 1, retry: 0, failure: 0, total: 1 })
  })
})

describe('healthEntryTitle', () => {
  it('names the outcome and the call time', () => {
    const title = healthEntryTitle({ t: 1700000000, o: 'retry' })
    expect(title.startsWith('Retry success · ')).toBe(true)
    expect(title).toContain('2023')
  })
})

describe('cooldownRemainingMs', () => {
  it('returns the remaining time for a future RFC3339 timestamp', () => {
    expect(cooldownRemainingMs('2030-01-01T00:01:00Z', Date.parse('2030-01-01T00:00:00Z'))).toBe(60_000)
  })

  it('returns null for a past cooldown', () => {
    expect(cooldownRemainingMs('2030-01-01T00:00:00Z', Date.parse('2030-01-01T00:01:00Z'))).toBeNull()
  })

  it('accepts epoch seconds', () => {
    expect(cooldownRemainingMs(1700000060, 1700000000_000)).toBe(60_000)
  })

  it('returns null for missing or unparsable values', () => {
    expect(cooldownRemainingMs(null, 0)).toBeNull()
    expect(cooldownRemainingMs(undefined, 0)).toBeNull()
    expect(cooldownRemainingMs('', 0)).toBeNull()
    expect(cooldownRemainingMs('not-a-date', 0)).toBeNull()
  })
})

describe('formatCooldown', () => {
  it('formats mm:ss under an hour', () => {
    expect(formatCooldown(90_000)).toBe('01:30')
    expect(formatCooldown(5_000)).toBe('00:05')
    expect(formatCooldown(0)).toBe('00:00')
  })

  it('formats hh:mm:ss past an hour', () => {
    expect(formatCooldown(3_661_000)).toBe('1:01:01')
  })
})
