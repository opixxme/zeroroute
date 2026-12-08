// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, test } from 'bun:test'
import type { ConnectionSummaryGroup, ProviderConnection } from '../../api/client'
import { createProviderSummaryLookup } from './providerStats'
import { getProviderStats } from './types'

function connection(id: string, overrides: Partial<ProviderConnection> = {}): ProviderConnection {
  return { id, provider: 'openai', name: id, authType: 'apikey', isActive: 1, testStatus: 'passed', apiKeyMasked: 'synthetic-mask', ...overrides } as ProviderConnection
}

function summarize(rows: ProviderConnection[]): ConnectionSummaryGroup[] {
  const buckets = new Map<string, ProviderConnection[]>()
  for (const row of rows) {
    const key = JSON.stringify([row.provider, row.authType])
    const bucket = buckets.get(key)
    if (bucket) bucket.push(row)
    else buckets.set(key, [row])
  }
  return [...buckets.values()].map((bucket) => {
    const stats = getProviderStats(bucket, bucket[0].provider)
    const firstError = bucket.find((row) => row.testStatus === 'error' || row.testStatus === 'failed' || (row.testStatus !== 'passed' && row.testStatus !== 'active' && !!row.lastError))
    return { ...stats, provider: bucket[0].provider, authType: bucket[0].authType, activeCount: bucket.filter((row) => row.isActive !== 0).length, errorOrder: firstError ? rows.indexOf(firstError) : undefined }
  })
}

describe('indexed provider statistics', () => {
  test('preserves provider isolation, auth unions, order, and first-error rules', () => {
    const connections = [
      connection('oauth-failed', { authType: 'oauth', testStatus: 'failed', lastError: null }),
      connection('other-provider', { provider: 'anthropic' }),
      connection('api-failed', { testStatus: 'error', lastError: 'first API error' }),
      connection('api-keyless', { authType: 'api_key', apiKeyMasked: undefined, isActive: 0, testStatus: undefined }),
      connection('cookie', { authType: 'cookie', isActive: 0 }),
      connection('api-passed', { lastError: 'stale failure' }),
    ]
    const lookup = createProviderSummaryLookup(summarize(connections))
    const filters: Array<string[] | undefined> = [undefined, [], ['oauth'], ['apikey'], ['api_key'], ['cookie'], ['missing'], ['apikey', 'api_key'], ['oauth', 'apikey'], ['apikey', 'apikey', 'api_key']]
    for (const provider of ['openai', 'anthropic', 'missing']) {
      for (const authTypes of filters) {
        const expected = getProviderStats(connections, provider, authTypes)
        expect(lookup(provider, authTypes)).toEqual({ ...expected, connections: [] })
      }
    }
  })

  test('rebuilding after an in-place edit does not retain old health or auth counts', () => {
    const rows = [connection('edited'), connection('disabled', { isActive: 0 })]
    const before = createProviderSummaryLookup(summarize(rows))
    expect(before('openai', ['apikey', 'api_key']).connected).toBe(1)
    rows[0].authType = 'oauth'
    rows[0].isActive = 0
    rows[0].testStatus = 'failed'
    rows[0].lastError = 'new failure'
    const after = createProviderSummaryLookup(summarize(rows))
    expect(after('openai').connected).toBe(0)
    expect(after('openai').allDisabled).toBe(true)
    expect(after('openai', ['apikey', 'api_key']).total).toBe(1)
    expect(after('openai', ['oauth']).latestError).toBe('new failure')
  })

  test('counts a 20000-key import without losing keys from auth-filtered selections', () => {
    const rows = Array.from({ length: 20000 }, (_, index) => connection(`import-${index}`, {
      provider: index % 2 === 0 ? 'openai' : 'anthropic',
      authType: index % 4 < 2 ? 'apikey' : 'api_key',
      isActive: index % 5 === 0 ? 0 : 1,
    }))
    const lookup = createProviderSummaryLookup(summarize(rows))
    for (const provider of ['openai', 'anthropic']) {
      const expected = getProviderStats(rows, provider, ['apikey', 'api_key'])
      expect(lookup(provider, ['apikey', 'api_key'])).toEqual({ ...expected, connections: [] })
      expect(lookup(provider).total).toBe(10000)
      expect(lookup(provider).connected).toBe(8000)
    }
  })
})
