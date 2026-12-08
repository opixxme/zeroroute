// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import type { ConnectionQuotaInfo, ConnectionUsageResponse } from '../../api/client'

/**
 * True when a quota pool was actually granted something and has none of it
 * left. A pool with total <= 0 is not an exhausted pool — it means the
 * account has no allocation at all (Qoder credits report total 0, and its
 * "expiresAt" is a 9999-12-31 sentinel), so counting it would flag a
 * perfectly healthy connection. This mirrors the guard in getCooldownInfo
 * (ProviderDetailView.svelte, step 2).
 */
export function isQuotaPoolExhausted(q: ConnectionQuotaInfo): boolean {
  const total = Number(q.total)
  if (!Number.isFinite(total) || total <= 0) return false
  return (
    (q.remainingPercentage !== undefined && Number(q.remainingPercentage) <= 0) ||
    (q.remaining !== undefined && Number(q.remaining) <= 0)
  )
}

/**
 * True when a quota reset is still ahead of this connection: a
 * rateLimitedUntil / modelLock_* timestamp on its raw data that has not
 * passed yet, or a resetAt in the future on any usage quota row. `props`
 * is the connection's merged raw fields (top-level data +
 * providerSpecificData + wire fields) — the same merge getCooldownInfo
 * reads — and `usage` is the connection's usage response, if loaded.
 * Unparseable timestamps count as no reset: a malformed value cannot prove
 * a reset is coming.
 */
export function hasFutureQuotaReset(
  props: Record<string, unknown>,
  usage: ConnectionUsageResponse | undefined,
  nowMs: number,
): boolean {
  for (const [k, v] of Object.entries(props)) {
    if ((k.startsWith('modelLock_') || k === 'rateLimitedUntil') && typeof v === 'string' && v) {
      const t = new Date(v).getTime()
      if (t && t > nowMs) return true
    }
  }
  const quotas = usage?.quotas
  if (quotas) {
    for (const [, q] of Object.entries(quotas)) {
      if (!q.resetAt) continue
      const t = new Date(q.resetAt).getTime()
      if (t && t > nowMs) return true
    }
  }
  return false
}

/**
 * True when a connection carries a 429/quota error but no reset is coming
 * for it. That is the stale-429 half of the "quota doesn't reset" signal:
 * the error code is never cleared until a new request outcome overwrites
 * it, and a keyless account never produces one, so the 429 sits there
 * forever — most of them are probe artefacts (errorCode 429 with lastError
 * "No API key"). A 429 WITH a reset ahead of it is not stale: the quota
 * really is exhausted until then, and the display says so.
 *
 * `lastErrorText` is the already-normalized message (see
 * normalizeLastError); `hasFutureReset` comes from hasFutureQuotaReset.
 */
export function hasStaleRateLimitError(
  errorCode: number | null | undefined,
  lastErrorText: string | null | undefined,
  hasFutureReset: boolean,
): boolean {
  if (hasFutureReset) return false
  if (errorCode === 429) return true
  const text = lastErrorText || ''
  return (
    text.includes('429') ||
    text.toLowerCase().includes('quota') ||
    text.toLowerCase().includes('exhausted')
  )
}

/**
 * True when a connection's usage reports at least one exhausted pool whose
 * reset time has already passed. That is the "quota doesn't reset" signal
 * the bulk-delete button targets: the quota should have come back, but the
 * display still reports 0%.
 *
 * getCooldownInfo only surfaces a 0% pool while its reset is still in the
 * future, so an expired one falls through silently there and needs this
 * own check. `nowMs` is Date.now() at the call site so tests can drive
 * the clock.
 */
export function hasExpiredZeroQuota(
  usage: ConnectionUsageResponse | undefined,
  nowMs: number,
): boolean {
  const quotas = usage?.quotas
  if (!quotas) return false
  for (const [, q] of Object.entries(quotas)) {
    if (!isQuotaPoolExhausted(q)) continue
    if (!q.resetAt) continue
    const t = new Date(q.resetAt).getTime()
    if (t && t <= nowMs) return true
  }
  return false
}

/** Next time-dependent quota/lock transition; Infinity when none is pending. */
export function nextQuotaResetAt(
  props: Record<string, unknown>,
  usage: ConnectionUsageResponse | undefined,
  nowMs: number,
): number {
  let next = Infinity
  for (const [key, value] of Object.entries(props)) {
    if (!key.startsWith('modelLock_') && key !== 'rateLimitedUntil') continue
    if (typeof value !== 'string' && typeof value !== 'number') continue
    const reset = new Date(value).getTime()
    if (reset > nowMs && reset < next) next = reset
  }
  for (const quota of Object.values(usage?.quotas ?? {})) {
    if (!quota.resetAt) continue
    const reset = new Date(quota.resetAt).getTime()
    if (reset > nowMs && reset < next) next = reset
  }
  return next
}
