// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { test, describe } from 'node:test'
import { strictEqual, deepStrictEqual } from 'node:assert'
import { buildApiKeyBulkPatch, type BulkKeysForm } from './bulkEditKeysPatch'

function form(over: Partial<BulkKeysForm> = {}): BulkKeysForm {
  return {
    limitKind: 'unchanged',
    dailyCostLimit: '',
    requestLimit: '',
    requestResetInterval: '',
    tokenQuota: '',
    rateLimitRpm: '',
    rateLimitTpm: '',
    rateLimitConcurrency: '',
    rateLimitRph: '',
    rateLimitRpd: '',
    queueTimeoutMs: '',
    limitMicros: '',
    limitTokens: '',
    budgetPeriod: '',
    alertPct: '',
    hardCutoff: 'unchanged',
    expiresAt: '',
    planId: '',
    allowedProviders: '',
    allowedCombos: '',
    allowedKinds: '',
    ipWhitelist: '',
    systemPrompt: '',
    ...over,
  }
}

describe('buildApiKeyBulkPatch', () => {
  test('blank fields are omitted, not zeroed', () => {
    const { patch, error } = buildApiKeyBulkPatch(form())
    deepStrictEqual(patch, {})
    strictEqual(error, undefined)
  })

  test('headline bulk fields apply together', () => {
    const { patch, error } = buildApiKeyBulkPatch(
      form({ limitKind: 'cost', dailyCostLimit: '2.5', requestLimit: '100', requestResetInterval: '60' }),
    )
    deepStrictEqual(patch, { limitKind: 'cost', dailyCostLimit: 2.5, requestLimit: 100, requestResetInterval: 60 })
    strictEqual(error, undefined)
  })

  test('explicit 0 clears a cap', () => {
    const { patch } = buildApiKeyBulkPatch(form({ dailyCostLimit: '0', tokenQuota: '0' }))
    deepStrictEqual(patch, { dailyCostLimit: 0, tokenQuota: 0 })
  })

  test('limitKind empty choice clears the kind; hardCutoff is tri-state', () => {
    const { patch } = buildApiKeyBulkPatch(form({ limitKind: '', hardCutoff: 'off' }))
    deepStrictEqual(patch, { limitKind: '', hardCutoff: false })
  })

  test('Key Limits hour/day caps apply together', () => {
    const { patch, error } = buildApiKeyBulkPatch(form({ rateLimitRph: '100', rateLimitRpd: '1000' }))
    deepStrictEqual(patch, { rateLimitRph: 100, rateLimitRpd: 1000 })
    strictEqual(error, undefined)
  })

  test('a JSON list must parse as an array', () => {
    const { patch } = buildApiKeyBulkPatch(form({ allowedProviders: '["openai"]', allowedKinds: '[]' }))
    deepStrictEqual(patch, { allowedProviders: '["openai"]', allowedKinds: '[]' })
    strictEqual(
      buildApiKeyBulkPatch(form({ allowedProviders: 'openai' })).error,
      'Allowed providers must be a JSON array, e.g. ["openai"]',
    )
  })

  test('bad numbers, periods and alert percentages are form errors', () => {
    strictEqual(
      buildApiKeyBulkPatch(form({ dailyCostLimit: '-1' })).error,
      'Daily USD limit must be a number of 0 or more',
    )
    strictEqual(
      buildApiKeyBulkPatch(form({ budgetPeriod: 'yearly' })).error,
      'Budget period must be daily, weekly, monthly or total',
    )
    strictEqual(
      buildApiKeyBulkPatch(form({ alertPct: '101' })).error,
      'Alert % must be a whole number between 0 and 100',
    )
  })
})
