// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import type { ConnectionSummaryGroup } from '../../api/client'
import type { ProviderStats } from './types'

function emptyStats(): ProviderStats {
  return { total: 0, connected: 0, errorCount: 0, noKeyCount: 0, allDisabled: false, latestError: undefined, connections: [] }
}


/** Merge auth-type buckets without downloading the accounts behind each count. */
export function createProviderSummaryLookup(groups: ConnectionSummaryGroup[]) {
  const providers = new Map<string, ConnectionSummaryGroup[]>()
  for (const group of groups) {
    const list = providers.get(group.provider)
    if (list) list.push(group)
    else providers.set(group.provider, [group])
  }
  return (providerId: string, authTypes?: string[]): ProviderStats => {
    const stats = emptyStats()
    let errorOrder = Infinity
    for (const group of providers.get(providerId) ?? []) {
      if (authTypes?.length && !authTypes.includes(group.authType)) continue
      stats.allDisabled = (stats.total === 0 || stats.allDisabled) && group.allDisabled
      stats.total += group.total
      stats.connected += group.connected
      stats.errorCount += group.errorCount
      stats.noKeyCount += group.noKeyCount
      if (group.errorCount > 0 && (group.errorOrder ?? Infinity) <= errorOrder) {
        stats.latestError = group.latestError
        errorOrder = group.errorOrder ?? Infinity
      }
    }
    return stats
  }
}
