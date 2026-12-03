// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)

/**
 * Status sort for the connections list on the provider detail page.
 * Pure helpers only — the view computes the per-connection signals (it owns
 * getCooldownInfo / isNonResettingQuota / connectionQuotas) and this module
 * owns the rank precedence and the stable, direction-aware ordering.
 */

export type ConnectionSortDirection = 'active-first' | 'inactive-first'

/**
 * The three signals the rank is built from. All three come from the
 * definitions the dashboard already uses — never from label text:
 * - `alive` / `dead`: isConnectionAlive / isConnectionDead
 *   (connectionHealth.ts, mirroring getProviderStats).
 * - `quotaExhausted`: the account cannot serve traffic because of quota —
 *   getCooldownInfo reports a lock or a quota exhaustion with a reset ahead
 *   of it, or isNonResettingQuota flags its quota state as stale (a 429 with
 *   no reset coming, or a 0% pool whose resetAt already passed).
 */
export interface ConnectionStatusSignals {
  alive: boolean
  dead: boolean
  quotaExhausted: boolean
}

/**
 * Status rank, lowest first (active-first order):
 * - 0 active: switched on, no failure — usable right now.
 * - 1 inactive, other: not alive and not dead — switched off, untested, or
 *   keyless without any recorded failure.
 * - 2 error: the last probe failed or a failure is recorded, but it is not
 *   a quota problem.
 * - 3 quota exhausted: quota-gated, last — the account cannot serve traffic
 *   until a reset (or, for the stale half, until someone fixes its state).
 *   Quota beats alive on purpose: a live lock means the account cannot
 *   serve traffic right now even though its last probe passed.
 */
export function connectionStatusRank(signals: ConnectionStatusSignals): number {
  if (signals.quotaExhausted) return 3
  if (signals.alive) return 0
  if (signals.dead) return 2
  return 1
}

/**
 * Stable sort by status rank. The input array is never mutated; ties keep
 * their original order (the caller's priority order). Reversing the
 * direction flips the rank groups only — within a rank the order stays
 * exactly as it was, so toggling back restores the previous list.
 */
export function sortConnectionsByStatus<T>(
  items: readonly T[],
  rankOf: (item: T) => number,
  direction: ConnectionSortDirection
): T[] {
  const indexed = items.map((item, index) => ({ item, index, rank: rankOf(item) }))
  indexed.sort((a, b) => {
    const byRank = direction === 'active-first' ? a.rank - b.rank : b.rank - a.rank
    return byRank !== 0 ? byRank : a.index - b.index
  })
  return indexed.map((entry) => entry.item)
}
