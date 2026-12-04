// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Cookies-JSON import planner.
//
// A cookies JSON export (Chrome DevTools "Copy all as JSON", a cookie-editor
// extension) pasted into the Add Connection modal becomes one connection per
// cookie set. Three shapes are accepted:
//
//   - Array of cookie objects (one account):
//     [{"name": "__Secure-1PSID", "value": "...", "domain": ".google.com"}, ...]
//   - Name-to-value map (one account, "name" key is the account name):
//     {"__Secure-1PSID": "...", "__Secure-1PSIDTS": "...", "name": "My account"}
//   - Array of sets (one account per element, each element one of the above).
//
// A top-level {"cookies": [...]} wrapper is unwrapped. A pasted value is
// never logged and never rendered back — the preview shows cookie NAMES
// only, never values.
import { combineCookieFields, splitCookieHeader } from './cookieSplit'

export interface CookieEntry {
  name: string
  value: string
}

/** One pasted cookie set: the cookies of one account, in pasted order. */
export interface CookieSet {
  /** Account name from the JSON ("name" key), if present. */
  name?: string
  entries: CookieEntry[]
}

export type CookiesJsonParse = { sets: CookieSet[]; error?: undefined } | { sets: []; error: 'invalid-json' | 'too-large' }

export interface JsonAccountPlan {
  name: string
  /** Stored credential, exactly as single-mode would store it. Never render. */
  apiKey: string
  providerSpecificData?: Record<string, unknown>
  /** Required-cookie names found in this set (preview display only). */
  found: string[]
  /** Required-cookie names not found (secondary ones never block). */
  missing: string[]
  blocked: boolean
  /** Why this set cannot become an account: 'missing-primary' | 'no-cookies' | 'missing-usertoken'. */
  reason?: 'missing-primary' | 'no-cookies' | 'missing-usertoken'
}

/** Pastes bigger than this are rejected without parsing. */
export const MAX_COOKIES_JSON_CHARS = 5_000_000

/** Preview rows rendered at most; the submit still creates every valid set. */
export const MAX_JSON_PREVIEW_ROWS = 50

// How each cookie provider's executor reads its credential. The stored
// apiKey is built to match what single-mode stores for the same provider,
// so the executor and the probe see the identical spelling:
//   - gemini-web / grok-web: the combined header (splitCookieHeader +
//     combineCookieFields), exactly as the dual-column form stores it.
//   - claude-web / perplexity-web / chatgpt-web: one labelled pair; the
//     executor passes a `name=value` spelling through as a Cookie header.
//   - muse-web / arena-ai / zai-web: the bare value; the executor labels it
//     itself (BDUSS=…, evaluation_session=…, Bearer …).
//   - copilot-web / yuanbao-web / notion-web / uc-web: the whole Cookie
//     header; these lanes forward the stored value verbatim.
//   - deepseek-web: the credential is a userToken (localStorage, not a
//     cookie) plus the WAF cookie, which rides in providerSpecificData.
interface CookieProviderSpec {
  /** Cookie names that satisfy the primary credential (any one, case-insensitive). Empty = any cookie. */
  primary: string[]
  /** Also extracted and shown in the preview; missing never blocks. */
  secondary?: string[]
  store: 'combined' | 'labeled' | 'bare' | 'header' | 'deepseek'
}

export const COOKIE_PROVIDER_SPECS: Record<string, CookieProviderSpec> = {
  'gemini-web': { primary: ['__Secure-1PSID'], secondary: ['__Secure-1PSIDTS'], store: 'combined' },
  'grok-web': { primary: ['sso'], secondary: ['sso-rw'], store: 'combined' },
  'claude-web': { primary: ['sessionKey'], store: 'labeled' },
  'perplexity-web': { primary: ['__Secure-next-auth.session-token'], store: 'labeled' },
  'chatgpt-web': { primary: ['__Secure-next-auth.session-token'], store: 'labeled' },
  'muse-web': { primary: ['bduss'], store: 'bare' },
  'arena-ai': { primary: ['token', 'evaluation_session'], store: 'bare' },
  'zai-web': { primary: ['token'], store: 'bare' },
  'deepseek-web': { primary: ['userToken'], store: 'deepseek' },
  'copilot-web': { primary: [], store: 'header' },
  'yuanbao-web': { primary: [], store: 'header' },
  'notion-web': { primary: ['token_v2'], store: 'header' },
  'uc-web': { primary: [], store: 'header' },
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function asString(value: unknown): string | null {
  return typeof value === 'string' ? value : null
}

// Lookup over a set's entries, keyed lowercase, last entry winning — the
// same whole-name match the executors use (__Secure-1PSID is a prefix of
// __Secure-1PSIDTS, so substring matching would sign with the wrong one).
function lookupMap(set: CookieSet): Map<string, CookieEntry> {
  const map = new Map<string, CookieEntry>()
  for (const entry of set.entries) {
    map.set(entry.name.toLowerCase(), entry)
  }
  return map
}

function headerOf(set: CookieSet, except: string[] = []): string {
  const skip = new Set(except.map((n) => n.toLowerCase()))
  const seen = new Set<string>()
  const parts: string[] = []
  for (const entry of set.entries) {
    const key = entry.name.toLowerCase()
    if (skip.has(key) || seen.has(key)) continue
    seen.add(key)
    parts.push(`${entry.name}=${entry.value}`)
  }
  return parts.join('; ')
}

// One cookie object (Chrome / EditThisCookie export row) into an entry.
// Extra fields (domain, path, expirationDate, ...) are ignored.
function entryFromCookieObject(obj: Record<string, unknown>): CookieEntry | null {
  const name = asString(obj.name)
  const value = asString(obj.value)
  if (!name || value === null) return null
  return { name, value }
}

// A top-level object is either one cookie object ({"name", "value"}) or a
// name-to-value map. The "name" key of a map is the account name.
function setFromObject(obj: Record<string, unknown>): CookieSet {
  const name = asString(obj.name)
  const value = asString(obj.value)
  if (name !== null && value !== null) {
    return { entries: [{ name, value }] }
  }
  const entries: CookieEntry[] = []
  let accountName: string | undefined
  for (const [key, raw] of Object.entries(obj)) {
    const v = asString(raw)
    if (v === null) continue
    if (key === 'name') {
      accountName = v
      continue
    }
    entries.push({ name: key, value: v })
  }
  return { name: accountName, entries }
}

function setFromArray(arr: unknown[]): CookieSet {
  const entries: CookieEntry[] = []
  for (const item of arr) {
    if (!isObject(item)) continue
    const entry = entryFromCookieObject(item)
    if (entry) entries.push(entry)
  }
  return { entries }
}

// An array value is one account when every element is a cookie object,
// otherwise one account per element (array of sets).
function setsFromValue(data: unknown): CookieSet[] {
  if (Array.isArray(data)) {
    if (data.length === 0) return []
    const allCookieObjects = data.every((item) => isObject(item) && asString(item.name) !== null && asString(item.value) !== null)
    if (allCookieObjects) return [setFromArray(data)]
    const sets: CookieSet[] = []
    for (const item of data) {
      if (Array.isArray(item)) sets.push(setFromArray(item))
      else if (isObject(item)) sets.push(setFromObject(item))
    }
    return sets
  }
  if (isObject(data)) return [setFromObject(data)]
  return []
}

// Parse pasted JSON into cookie sets. Never throws; a malformed paste is a
// plain error code, and the parser message is deliberately not included —
// it can quote a fragment of a pasted cookie value.
export function parseCookiesJson(text: string): CookiesJsonParse {
  const trimmed = text.trim()
  if (!trimmed) return { sets: [] }
  if (trimmed.length > MAX_COOKIES_JSON_CHARS) {
    return { sets: [], error: 'too-large' }
  }
  let data: unknown
  try {
    data = JSON.parse(trimmed)
  } catch {
    return { sets: [], error: 'invalid-json' }
  }
  if (isObject(data) && Array.isArray(data.cookies)) data = data.cookies
  return { sets: setsFromValue(data) }
}

// Collision-free "<base> N" names, the same rule planBulkAdd uses:
// connections are upserted by name, so a generated name must never reuse an
// existing one — or one assigned earlier in the same batch.
export function assignJsonAccountNames(bases: (string | undefined)[], existingNames?: string[] | null): string[] {
  const used = new Set((existingNames ?? []).map((n) => (typeof n === 'string' ? n.toLowerCase() : '')))
  return bases.map((base) => {
    const b = (base ?? '').trim() || 'Key'
    let idx = 1
    let name = `${b} ${idx}`
    while (used.has(name.toLowerCase())) {
      idx += 1
      name = `${b} ${idx}`
    }
    used.add(name.toLowerCase())
    return name
  })
}

function planOne(set: CookieSet, spec: CookieProviderSpec, providerId: string, name: string): JsonAccountPlan {
  const lookup = lookupMap(set)
  const find = (names: string[]): CookieEntry | undefined => {
    for (const n of names) {
      const hit = lookup.get(n.toLowerCase())
      if (hit) return hit
    }
    return undefined
  }

  if (spec.store === 'deepseek') {
    const token = find(['userToken'])
    if (!token) {
      return { name, apiKey: '', found: [], missing: ['userToken'], blocked: true, reason: 'missing-usertoken' }
    }
    const waf = headerOf(set, ['userToken', 'name'])
    const plan: JsonAccountPlan = {
      name,
      apiKey: token.value,
      found: ['userToken'],
      missing: [],
      blocked: false,
    }
    if (waf) plan.providerSpecificData = { deepSeekCookie: waf }
    return plan
  }

  if (spec.store === 'header') {
    if (set.entries.length === 0) {
      return { name, apiKey: '', found: [], missing: [], blocked: true, reason: 'no-cookies' }
    }
    const primary = spec.primary.length > 0 ? find(spec.primary) : undefined
    if (spec.primary.length > 0 && !primary) {
      return { name, apiKey: '', found: [], missing: [...spec.primary], blocked: true, reason: 'missing-primary' }
    }
    return {
      name,
      apiKey: headerOf(set),
      found: primary ? [primary.name] : [`${set.entries.length} cookies`],
      missing: [],
      blocked: false,
    }
  }

  if (spec.store === 'combined') {
    const split = splitCookieHeader(headerOf(set), providerId as 'gemini-web' | 'grok-web')
    if (!split) {
      return { name, apiKey: '', found: [], missing: [...spec.primary], blocked: true, reason: 'missing-primary' }
    }
    const found = [spec.primary[0]]
    const missing = spec.secondary && !lookup.get(spec.secondary[0].toLowerCase()) ? [...spec.secondary] : []
    if (spec.secondary && lookup.get(spec.secondary[0].toLowerCase())) found.push(spec.secondary[0])
    return {
      name,
      apiKey: combineCookieFields(split.primary, split.secondary, providerId as 'gemini-web' | 'grok-web'),
      found,
      missing,
      blocked: false,
    }
  }

  const primary = find(spec.primary)
  if (!primary) {
    return { name, apiKey: '', found: [], missing: [...spec.primary], blocked: true, reason: 'missing-primary' }
  }
  return {
    name,
    apiKey: spec.store === 'labeled' ? `${spec.primary[0]}=${primary.value}` : primary.value,
    found: [primary.name],
    missing: [],
    blocked: false,
  }
}

// Turn parsed sets into one account plan per set for the current provider.
// Unknown providers plan nothing — the JSON tab only renders for cookie
// providers, whose ids are all in COOKIE_PROVIDER_SPECS.
export function planJsonAccounts(sets: CookieSet[], providerId: string, existingNames?: string[] | null): JsonAccountPlan[] {
  const spec = COOKIE_PROVIDER_SPECS[providerId]
  if (!spec) return []
  const names = assignJsonAccountNames(
    sets.map((s) => s.name),
    existingNames ?? []
  )
  return sets.map((set, i) => planOne(set, spec, providerId, names[i]))
}
