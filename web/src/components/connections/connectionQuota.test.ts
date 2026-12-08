// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, test } from 'bun:test'
import {
  hasExpiredZeroQuota,
  hasFutureQuotaReset,
  hasStaleRateLimitError,
  isQuotaPoolExhausted,
  nextQuotaResetAt,
} from './connectionQuota'

const NOW = new Date('2026-12-02T12:00:00Z').getTime()
const PAST = '2026-11-28T02:26:00Z'
const FUTURE = '2026-12-05T02:26:00Z'

describe('isQuotaPoolExhausted', () => {
  test('0% remaining with a granted total is exhausted', () => {
    expect(isQuotaPoolExhausted({ total: 100, remainingPercentage: 0 })).toBe(true)
    expect(isQuotaPoolExhausted({ total: 100, remaining: 0 })).toBe(true)
  })

  test('remaining above zero is not exhausted', () => {
    expect(isQuotaPoolExhausted({ total: 100, remainingPercentage: 42 })).toBe(false)
    expect(isQuotaPoolExhausted({ total: 100, remaining: 5 })).toBe(false)
  })

  test('total zero means no allocation, never exhausted', () => {
    expect(isQuotaPoolExhausted({ total: 0, remainingPercentage: 0 })).toBe(false)
    expect(isQuotaPoolExhausted({ remainingPercentage: 0 })).toBe(false)
  })
})

describe('hasFutureQuotaReset', () => {
  test('future lock timestamp counts', () => {
    expect(hasFutureQuotaReset({ modelLock_foo: FUTURE }, undefined, NOW)).toBe(true)
    expect(hasFutureQuotaReset({ rateLimitedUntil: FUTURE }, undefined, NOW)).toBe(true)
  })

  test('expired lock timestamps do not count', () => {
    expect(hasFutureQuotaReset({ modelLock_foo: PAST, rateLimitedUntil: PAST }, undefined, NOW)).toBe(
      false,
    )
  })

  test('future usage resetAt counts even without locks', () => {
    expect(
      hasFutureQuotaReset(
        {},
        { quotas: { 'some-model': { total: 100, remainingPercentage: 50, resetAt: FUTURE } } },
        NOW,
      ),
    ).toBe(true)
  })

  test('expired usage resetAt does not count', () => {
    expect(
      hasFutureQuotaReset(
        {},
        { quotas: { 'some-model': { total: 100, remainingPercentage: 0, resetAt: PAST } } },
        NOW,
      ),
    ).toBe(false)
  })

  test('unparseable timestamps do not count as a reset', () => {
    expect(hasFutureQuotaReset({ modelLock_foo: 'not-a-date' }, undefined, NOW)).toBe(false)
  })
})

describe('nextQuotaResetAt', () => {
  test('a key without pending locks or resets needs no timer', () => {
    expect(nextQuotaResetAt({}, undefined, NOW)).toBe(Infinity)
    expect(nextQuotaResetAt({ rateLimitedUntil: PAST, modelLock_bad: 'not-a-date', expiresAt: FUTURE }, undefined, NOW)).toBe(Infinity)
  })

  test('visits every lock and quota boundary in chronological order', () => {
    const first = new Date(NOW + 1000).toISOString()
    const second = new Date(NOW + 2000).toISOString()
    const third = new Date(NOW + 3000).toISOString()
    const props = { modelLock_model: third, rateLimitedUntil: first }
    const usage = { quotas: { model: { total: 100, remaining: 0, resetAt: second } } }
    expect(nextQuotaResetAt(props, usage, NOW)).toBe(NOW + 1000)
    expect(nextQuotaResetAt(props, usage, NOW + 1000)).toBe(NOW + 2000)
    expect(nextQuotaResetAt(props, usage, NOW + 2000)).toBe(NOW + 3000)
    expect(nextQuotaResetAt(props, usage, NOW + 3000)).toBe(Infinity)
    expect(hasExpiredZeroQuota(usage, NOW + 2000)).toBe(true)
  })

  test('normal-quota reset timestamps still release a pending stale-429 gate', () => {
    const usage = { quotas: { model: { total: 100, remaining: 50, resetAt: FUTURE } } }
    expect(nextQuotaResetAt({}, usage, NOW)).toBe(Date.parse(FUTURE))
    expect(nextQuotaResetAt({}, usage, Date.parse(FUTURE))).toBe(Infinity)
    expect(hasStaleRateLimitError(429, null, hasFutureQuotaReset({}, usage, Date.parse(FUTURE)))).toBe(true)
  })
})

describe('hasStaleRateLimitError', () => {
  test('429 without a future reset is stale', () => {
    expect(hasStaleRateLimitError(429, 'No API key', false)).toBe(true)
  })

  test('429 with a future reset is not stale', () => {
    expect(hasStaleRateLimitError(429, 'No API key', true)).toBe(false)
  })

  test('quota-ish lastError without a future reset is stale', () => {
    expect(hasStaleRateLimitError(undefined, 'HTTP 429 Too Many Requests', false)).toBe(true)
    expect(hasStaleRateLimitError(401, 'quota exhausted for this key', false)).toBe(true)
  })

  test('quota-ish lastError with a future reset is not stale', () => {
    expect(hasStaleRateLimitError(undefined, 'HTTP 429 Too Many Requests', true)).toBe(false)
  })

  test('plain 401 "No API key" is not a stale quota error', () => {
    expect(hasStaleRateLimitError(401, 'No API key', false)).toBe(false)
    expect(hasStaleRateLimitError(undefined, null, false)).toBe(false)
  })
})

describe('hasExpiredZeroQuota', () => {
  test('0% with resetAt in the past counts', () => {
    expect(
      hasExpiredZeroQuota(
        { quotas: { 'gemini-3-flash': { total: 100, remainingPercentage: 0, resetAt: PAST } } },
        NOW,
      ),
    ).toBe(true)
  })

  test('0% with resetAt still in the future does not count', () => {
    expect(
      hasExpiredZeroQuota(
        { quotas: { 'gemini-3-flash': { total: 100, remainingPercentage: 0, resetAt: FUTURE } } },
        NOW,
      ),
    ).toBe(false)
  })

  test('0% without a resetAt does not count', () => {
    expect(
      hasExpiredZeroQuota({ quotas: { 'gemini-3-flash': { total: 100, remaining: 0 } } }, NOW),
    ).toBe(false)
  })

  test('non-zero remaining does not count even with an expired resetAt', () => {
    expect(
      hasExpiredZeroQuota(
        { quotas: { 'gemini-3-flash': { total: 100, remainingPercentage: 50, resetAt: PAST } } },
        NOW,
      ),
    ).toBe(false)
  })

  test('array-form quotas are checked too', () => {
    expect(
      hasExpiredZeroQuota(
        { quotas: [{ total: 10, remaining: 0, resetAt: PAST }] },
        NOW,
      ),
    ).toBe(true)
  })

  test('missing or empty usage does not count', () => {
    expect(hasExpiredZeroQuota(undefined, NOW)).toBe(false)
    expect(hasExpiredZeroQuota({}, NOW)).toBe(false)
    expect(hasExpiredZeroQuota({ quotas: {} }, NOW)).toBe(false)
  })
})
