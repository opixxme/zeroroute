// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, test } from 'bun:test'
import {
  getConnectionHealth,
  isConnectionAlive,
  isConnectionDead,
  isConnectionKeyless,
} from './connectionHealth'
import type { ProviderConnection } from '../../api/client'

function conn(overrides: Partial<ProviderConnection> = {}): ProviderConnection {
  return {
    id: 'conn-1',
    provider: 'openai',
    authType: 'apikey',
    isActive: 1,
    testStatus: 'active',
    lastError: null,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    ...overrides,
  } as ProviderConnection
}

describe('getConnectionHealth', () => {
  test('counts total, alive, dead and keyless from the same list', () => {
    const list = [
      conn({ id: 'c1', testStatus: 'active', lastError: null, apiKeyMasked: 'sk-•••abcd' }),
      conn({ id: 'c2', testStatus: 'error', lastError: 'Invalid API key' }),
      conn({ id: 'c3', testStatus: 'unknown', lastError: null }),
      conn({ id: 'c4', isActive: 0, testStatus: 'active', lastError: null }),
    ]
    expect(getConnectionHealth(list)).toEqual({ total: 4, alive: 2, dead: 1, noKey: 3 })
  })

  test('an empty list reports all zeros', () => {
    expect(getConnectionHealth([])).toEqual({ total: 0, alive: 0, dead: 0, noKey: 0 })
  })
})

describe('isConnectionKeyless', () => {
  test('an apikey connection without a mask is keyless', () => {
    expect(isConnectionKeyless(conn({ authType: 'apikey', apiKeyMasked: undefined }))).toBe(true)
    expect(isConnectionKeyless(conn({ authType: 'api_key', apiKeyMasked: '' }))).toBe(true)
  })

  test('an apikey connection with a mask is not keyless', () => {
    expect(isConnectionKeyless(conn({ authType: 'apikey', apiKeyMasked: 'sk-•••abcd' }))).toBe(false)
  })

  test('oauth and cookie lanes are never called keyless — their sessions are not visible here', () => {
    expect(isConnectionKeyless(conn({ authType: 'oauth', apiKeyMasked: undefined }))).toBe(false)
    expect(isConnectionKeyless(conn({ authType: 'cookie', apiKeyMasked: undefined }))).toBe(false)
  })
})

describe('isConnectionAlive / isConnectionDead', () => {
  test('a switched-on connection with a passed probe is alive, not dead', () => {
    const c = conn({ testStatus: 'passed', lastError: null })
    expect(isConnectionAlive(c)).toBe(true)
    expect(isConnectionDead(c)).toBe(false)
  })

  test('a failed probe is dead even when the connection is still switched on', () => {
    const c = conn({ testStatus: 'failed', lastError: 'Network timeout' })
    expect(isConnectionAlive(c)).toBe(false)
    expect(isConnectionDead(c)).toBe(true)
  })

  test('a switched-off connection is neither alive nor dead', () => {
    const c = conn({ isActive: 0, testStatus: 'active', lastError: null })
    expect(isConnectionAlive(c)).toBe(false)
    expect(isConnectionDead(c)).toBe(false)
  })

  test('an untested connection with no failure counts as alive, matching getProviderStats', () => {
    const c = conn({ testStatus: 'unknown', lastError: null })
    expect(isConnectionAlive(c)).toBe(true)
    expect(isConnectionDead(c)).toBe(false)
  })
})
