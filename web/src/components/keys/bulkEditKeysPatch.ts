// 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Pure builder for the "Edit N keys" bulk dialog (PATCH /api/keys/bulk).
// Kept out of the Svelte component so `bun test` can drive it: a blank field
// means "leave unchanged" — the one exception is the limitKind select, whose
// "All set limits" choice sends an explicit empty string to clear the choice
// back to "not chosen". A non-number, a bad budget period or a malformed
// JSON list is a form error, not a 400 after Apply.
import type { APIKeyPolicy } from '../../api/client'

export type BulkLimitKindChoice = 'unchanged' | '' | 'tokens' | 'cost' | 'requests'
export type BulkTriState = 'unchanged' | 'on' | 'off'

export interface BulkKeysForm {
  limitKind: BulkLimitKindChoice
  dailyCostLimit: string
  requestLimit: string
  requestResetInterval: string
  tokenQuota: string
  rateLimitRpm: string
  rateLimitTpm: string
  rateLimitConcurrency: string
  rateLimitRph: string
  rateLimitRpd: string
  queueTimeoutMs: string
  limitMicros: string
  limitTokens: string
  budgetPeriod: string
  alertPct: string
  hardCutoff: BulkTriState
  expiresAt: string
  planId: string
  allowedProviders: string
  allowedCombos: string
  allowedKinds: string
  ipWhitelist: string
  systemPrompt: string
}

type BulkKeysPatch = Omit<APIKeyPolicy, 'permissions'>

function parseNumber(
  raw: string,
  field: string,
  patch: BulkKeysPatch,
  key: keyof BulkKeysPatch,
  integer: boolean,
): string | undefined {
  const trimmed = raw.trim()
  if (trimmed === '') return undefined
  const n = Number(trimmed)
  if (!Number.isFinite(n) || n < 0 || (integer && !Number.isInteger(n))) {
    return `${field} must be a number of 0 or more`
  }
  ;(patch as Record<string, unknown>)[key] = n
  return undefined
}

function parseJsonList(raw: string, field: string, patch: BulkKeysPatch, key: keyof BulkKeysPatch): string | undefined {
  const trimmed = raw.trim()
  if (trimmed === '') return undefined
  try {
    const parsed: unknown = JSON.parse(trimmed)
    if (!Array.isArray(parsed)) return `${field} must be a JSON array, e.g. ["openai"]`
  } catch {
    return `${field} must be a JSON array, e.g. ["openai"]`
  }
  ;(patch as Record<string, unknown>)[key] = trimmed
  return undefined
}

/** Builds the shared policy patch from the dialog's string fields. */
export function buildApiKeyBulkPatch(form: BulkKeysForm): {
  patch: BulkKeysPatch
  error?: string
} {
  const patch: BulkKeysPatch = {}
  if (form.limitKind !== 'unchanged') patch.limitKind = form.limitKind
  const numbers: Array<[string, string, keyof BulkKeysPatch, boolean]> = [
    ['Daily USD limit', form.dailyCostLimit, 'dailyCostLimit', false],
    ['Request limit', form.requestLimit, 'requestLimit', true],
    ['Request window (minutes)', form.requestResetInterval, 'requestResetInterval', true],
    ['Token quota', form.tokenQuota, 'tokenQuota', true],
    ['Rate limit (RPM)', form.rateLimitRpm, 'rateLimitRpm', true],
    ['Rate limit (TPM)', form.rateLimitTpm, 'rateLimitTpm', true],
    ['Concurrency', form.rateLimitConcurrency, 'rateLimitConcurrency', true],
    ['Rate limit (requests/hour)', form.rateLimitRph, 'rateLimitRph', true],
    ['Rate limit (requests/day)', form.rateLimitRpd, 'rateLimitRpd', true],
    ['Queue timeout (ms)', form.queueTimeoutMs, 'queueTimeoutMs', true],
    ['Budget (USD micros)', form.limitMicros, 'limitMicros', true],
    ['Budget (tokens)', form.limitTokens, 'limitTokens', true],
  ]
  for (const [field, raw, key, integer] of numbers) {
    const error = parseNumber(raw, field, patch, key, integer)
    if (error) return { patch, error }
  }
  const budgetPeriod = form.budgetPeriod.trim()
  if (budgetPeriod !== '') {
    if (!['daily', 'weekly', 'monthly', 'total'].includes(budgetPeriod)) {
      return { patch, error: 'Budget period must be daily, weekly, monthly or total' }
    }
    patch.budgetPeriod = budgetPeriod
  }
  const alertPct = form.alertPct.trim()
  if (alertPct !== '') {
    const n = Number(alertPct)
    if (!Number.isFinite(n) || !Number.isInteger(n) || n < 0 || n > 100) {
      return { patch, error: 'Alert % must be a whole number between 0 and 100' }
    }
    patch.alertPct = n
  }
  if (form.hardCutoff !== 'unchanged') patch.hardCutoff = form.hardCutoff === 'on'
  if (form.expiresAt.trim() !== '') patch.expiresAt = form.expiresAt.trim()
  if (form.planId.trim() !== '') patch.planId = form.planId.trim()
  const lists: Array<[string, string, keyof BulkKeysPatch]> = [
    ['Allowed providers', form.allowedProviders, 'allowedProviders'],
    ['Allowed combos', form.allowedCombos, 'allowedCombos'],
    ['Allowed kinds', form.allowedKinds, 'allowedKinds'],
    ['IP allowlist', form.ipWhitelist, 'ipWhitelist'],
  ]
  for (const [field, raw, key] of lists) {
    const error = parseJsonList(raw, field, patch, key)
    if (error) return { patch, error }
  }
  if (form.systemPrompt.trim() !== '') patch.systemPrompt = form.systemPrompt
  return { patch }
}
