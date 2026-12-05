// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, it } from 'bun:test'
import {
  classifyZCodeBonusClaim,
  formatZCodeBonusEndsAt,
  formatZCodeBonusGrants,
} from './zcodeBonus'

describe('classifyZCodeBonusClaim', () => {
  it('maps success, already-claimed, exhausted and verify-required by code', () => {
    expect(classifyZCodeBonusClaim({ ok: true, code: 0 }).kind).toBe('success')
    expect(
      classifyZCodeBonusClaim({ ok: true, code: 1003, alreadyClaimed: true }).kind,
    ).toBe('alreadyClaimed')
    expect(classifyZCodeBonusClaim({ ok: false, code: 1005 }).kind).toBe('exhausted')
    expect(classifyZCodeBonusClaim({ ok: false, code: 3007, verifyRequired: true }).kind).toBe(
      'verifyRequired',
    )
  })

  it('treats 1003 as already-claimed even without the flag, and 3007 as verify-required', () => {
    expect(classifyZCodeBonusClaim({ ok: true, code: 1003 }).kind).toBe('alreadyClaimed')
    expect(classifyZCodeBonusClaim({ ok: false, code: 3007 }).kind).toBe('verifyRequired')
  })

  it('falls back to a generic error with the upstream message', () => {
    const res = classifyZCodeBonusClaim({ ok: false, code: 4001, error: 'plan not found' })
    expect(res.kind).toBe('error')
    expect(res.message).toBe('plan not found')
  })

  it('prefers the upstream message for success and already-claimed', () => {
    expect(
      classifyZCodeBonusClaim({ ok: true, code: 0, message: 'Claimed!' }).message,
    ).toBe('Claimed!')
    expect(
      classifyZCodeBonusClaim({ ok: true, code: 1003, message: 'Already yours.' }).message,
    ).toBe('Already yours.')
  })
})

describe('formatZCodeBonusGrants', () => {
  it('formats a grant with thousands separators and hides a missing one', () => {
    expect(formatZCodeBonusGrants(5000000)).toBe('5,000,000')
    expect(formatZCodeBonusGrants(0)).toBe('')
    expect(formatZCodeBonusGrants(undefined)).toBe('')
    expect(formatZCodeBonusGrants(-1)).toBe('')
  })
})

describe('formatZCodeBonusEndsAt', () => {
  it('renders a date and returns null for a missing or invalid bound', () => {
    expect(formatZCodeBonusEndsAt('2026-11-04T15:59:59Z', 'en-US')).toContain('2026')
    expect(formatZCodeBonusEndsAt(undefined)).toBeNull()
    expect(formatZCodeBonusEndsAt('not-a-date')).toBeNull()
  })
})
