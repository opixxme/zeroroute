// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import type { ProviderConnection } from '../../api/client'

/**
 * Connection-health summary for the dashboard landing page, computed from
 * the connections the app already loaded — no extra endpoint, no hardcoded
 * numbers. The alive/dead rules mirror `getProviderStats` in `./types`
 * exactly, so the cards and the provider list can never disagree about what
 * counts as alive or dead.
 */
export interface ConnectionHealth {
  total: number
  alive: number
  dead: number
  /** API-key connections with nothing on file (see `isConnectionKeyless`). */
  noKey: number
}

/**
 * A connection authenticates with a stored credential when the list API
 * carries its mask. The server only ships the mask (`apiKeyMasked`) when
 * `data.accessToken` or `data.apiKey` is non-empty, and the raw secret never
 * leaves the server — so the mask's presence is the only credential signal
 * the browser is allowed to see.
 */
export function hasConnectionCredential(
  c: Pick<ProviderConnection, 'apiKeyMasked'>
): boolean {
  return typeof c.apiKeyMasked === 'string' && c.apiKeyMasked.length > 0
}

/**
 * "No API key": an API-key connection with nothing on file. OAuth and cookie
 * lanes are deliberately excluded — they authenticate with sessions whose
 * presence this list endpoint does not expose, so calling them keyless would
 * be a claim about a credential the browser cannot see.
 */
export function isConnectionKeyless(
  c: Pick<ProviderConnection, 'authType' | 'apiKeyMasked'>
): boolean {
  return (c.authType === 'apikey' || c.authType === 'api_key') && !hasConnectionCredential(c)
}

/**
 * Alive, as `getProviderStats` defines connected: switched on, and either
 * its last probe passed or it carries no failure at all.
 */
export function isConnectionAlive(
  c: Pick<ProviderConnection, 'isActive' | 'testStatus' | 'lastError'>
): boolean {
  return (
    c.isActive === 1 &&
    (c.testStatus === 'active' ||
      c.testStatus === 'passed' ||
      (c.testStatus !== 'error' && c.testStatus !== 'failed' && !c.lastError))
  )
}

/**
 * Dead, as `getProviderStats` defines error: its last probe failed, or it
 * carries a failure while its probe never passed.
 */
export function isConnectionDead(
  c: Pick<ProviderConnection, 'testStatus' | 'lastError'>
): boolean {
  return (
    c.testStatus === 'error' ||
    c.testStatus === 'failed' ||
    (c.testStatus !== 'active' && c.testStatus !== 'passed' && !!c.lastError)
  )
}

export function getConnectionHealth(connections: ProviderConnection[]): ConnectionHealth {
  let alive = 0
  let dead = 0
  let noKey = 0
  for (const c of connections) {
    if (isConnectionAlive(c)) alive++
    if (isConnectionDead(c)) dead++
    if (isConnectionKeyless(c)) noKey++
  }
  return { total: connections.length, alive, dead, noKey }
}
