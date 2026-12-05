// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Pure helpers for the per-account health monitor (port of n9router's
// account-health squares): the strip of the last 100 chat outcomes per
// connection plus the cooldown countdown. Kept free of Svelte so bun can
// test them directly.
import type { AccountHealth, AccountHealthOutcome } from '../../api/client'

export const HEALTH_OUTCOME_CLASS: Record<AccountHealthOutcome, string> = {
  // Same traffic-light reading as the quota bars: green = first-try success,
  // amber = success after a retry, red = failed attempt.
  success: 'bg-green-500',
  retry: 'bg-amber-500',
  failure: 'bg-red-500',
}

export const HEALTH_OUTCOME_LABEL: Record<AccountHealthOutcome, string> = {
  success: 'Success',
  retry: 'Retry success',
  failure: 'Failed',
}

/** Counts the stored window, ignoring entries with an unknown outcome. */
export function healthCounts(health: AccountHealth | null | undefined): {
  success: number
  retry: number
  failure: number
  total: number
} {
  if (!health) return { success: 0, retry: 0, failure: 0, total: 0 }
  const entries = Array.isArray(health.entries) ? health.entries : []
  let success = 0
  let retry = 0
  let failure = 0
  for (const entry of entries) {
    if (entry.o === 'success') success++
    else if (entry.o === 'retry') retry++
    else if (entry.o === 'failure') failure++
  }
  return { success, retry, failure, total: success + retry + failure }
}

/** Human tooltip for one square: outcome + local time of the call. */
export function healthEntryTitle(entry: { t: number; o: AccountHealthOutcome }): string {
  const label = HEALTH_OUTCOME_LABEL[entry.o] ?? entry.o
  const when = Number.isFinite(entry.t) ? new Date(entry.t * 1000).toLocaleString() : 'unknown time'
  return `${label} · ${when}`
}

/**
 * Cooldown remaining from a `rateLimitedUntil` timestamp (RFC3339 or epoch
 * seconds) against `nowMs`. Null when there is no cooldown or it already
 * passed, so the caller renders nothing instead of a stale timer.
 */
export function cooldownRemainingMs(rateLimitedUntil: string | number | null | undefined, nowMs: number): number | null {
  if (rateLimitedUntil === null || rateLimitedUntil === undefined || rateLimitedUntil === '') return null
  const untilMs =
    typeof rateLimitedUntil === 'number'
      ? rateLimitedUntil < 1e12
        ? rateLimitedUntil * 1000
        : rateLimitedUntil
      : Date.parse(rateLimitedUntil)
  if (!Number.isFinite(untilMs)) return null
  const remaining = untilMs - nowMs
  return remaining > 0 ? remaining : null
}

/** mm:ss (or hh:mm:ss past an hour) for the countdown badge. */
export function formatCooldown(ms: number): string {
  const totalSeconds = Math.max(0, Math.floor(ms / 1000))
  const hours = Math.floor(totalSeconds / 3600)
  const minutes = Math.floor((totalSeconds % 3600) / 60)
  const seconds = totalSeconds % 60
  const mm = String(minutes).padStart(2, '0')
  const ss = String(seconds).padStart(2, '0')
  return hours > 0 ? `${hours}:${mm}:${ss}` : `${mm}:${ss}`
}
