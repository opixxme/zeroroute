// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, test } from 'vitest'
import {
  COOKIE_GUIDE_IDS,
  COOKIE_GUIDE_KINDS,
  REGISTRY_COOKIE_GUIDE_IDS,
  REGISTRY_LESS_COOKIE_GUIDE_IDS,
  getCookieGuide,
  type CookieGuideKind,
} from './cookie-guide'

describe('cookie guide table', () => {
  test('covers exactly the 14 reference providers, no duplicates', () => {
    expect(COOKIE_GUIDE_IDS).toHaveLength(14)
    expect(new Set(COOKIE_GUIDE_IDS).size).toBe(COOKIE_GUIDE_IDS.length)
    expect([...COOKIE_GUIDE_IDS].sort()).toEqual([
      'arena-ai',
      'chatgpt-web',
      'claude-web',
      'copilot-web',
      'deepseek-web',
      'gemini-web',
      'grok-web',
      'kimi-web',
      'muse-web',
      'notion-web',
      'perplexity-web',
      'uc-web',
      'yuanbao-web',
      'zai-web',
    ])
  })

  test('registry and registry-less ids partition the table exactly', () => {
    expect([...REGISTRY_COOKIE_GUIDE_IDS, ...REGISTRY_LESS_COOKIE_GUIDE_IDS].sort()).toEqual([...COOKIE_GUIDE_IDS].sort())
    expect(REGISTRY_LESS_COOKIE_GUIDE_IDS).toEqual(['chatgpt-web', 'kimi-web'])
    const overlap = REGISTRY_COOKIE_GUIDE_IDS.filter((id) => REGISTRY_LESS_COOKIE_GUIDE_IDS.includes(id))
    expect(overlap).toEqual([])
  })

  test('every entry has a site, a valid kind, and at least one required cookie', () => {
    for (const id of COOKIE_GUIDE_IDS) {
      const guide = getCookieGuide(id)
      expect(guide).toBeDefined()
      expect(guide!.id).toBe(id)
      expect(guide!.site).toBeTruthy()
      expect(COOKIE_GUIDE_KINDS).toContain(guide!.kind)
      expect(guide!.required.length).toBeGreaterThanOrEqual(1)
      for (const name of guide!.required) expect(name).toBeTruthy()
      expect(guide!.format).toBeTruthy()
      expect(guide!.steps.length).toBeGreaterThanOrEqual(3)
      // The first step always names the site to open.
      expect(guide!.steps[0]).toContain(guide!.site)
    }
  })

  test('storage entries name Local Storage; header entries paste a full header', () => {
    for (const id of COOKIE_GUIDE_IDS) {
      const guide = getCookieGuide(id)!
      if (guide.kind === 'storage') {
        expect(guide.storage).toBe('Local Storage')
        expect(guide.format).toBe('<value> only')
      }
      if (guide.kind === 'header') {
        expect(guide.format).toContain(';')
      }
      if (guide.kind === 'cookie') {
        expect(guide.format).toContain(`${guide.required[0]}=`)
      }
      if (guide.kind === 'value') {
        expect(guide.format).toBe('<value> only')
      }
    }
  })

  test('kind counts match the reference table', () => {
    const kinds = COOKIE_GUIDE_IDS.map((id) => getCookieGuide(id)!.kind)
    const count = (kind: CookieGuideKind) => kinds.filter((k) => k === kind).length
    expect(count('cookie')).toBe(5)
    expect(count('value')).toBe(2)
    expect(count('header')).toBe(4)
    expect(count('storage')).toBe(3)
  })
})

describe('getCookieGuide', () => {
  test('unknown or empty id returns undefined instead of a generic guess', () => {
    expect(getCookieGuide('openai')).toBeUndefined()
    expect(getCookieGuide('')).toBeUndefined()
    expect(getCookieGuide('kimi')).toBeUndefined()
  })

  test('gemini-web keeps the reference explicit steps and format', () => {
    const guide = getCookieGuide('gemini-web')!
    expect(guide.required).toEqual(['__Secure-1PSID'])
    expect(guide.optional).toEqual(['__Secure-1PSIDTS'])
    expect(guide.format).toBe('__Secure-1PSID=<value>; __Secure-1PSIDTS=<value>')
    expect(guide.steps).toHaveLength(4)
    expect(guide.steps[2]).toContain('__Secure-1PSIDTS')
    expect(guide.notes?.join(' ')).toContain('Firefox')
  })

  test('chatgpt-web documents the chunked session token', () => {
    const guide = getCookieGuide('chatgpt-web')!
    expect(guide.required).toEqual(['__Secure-next-auth.session-token'])
    expect(guide.optional).toContain('cf_clearance')
    expect(guide.notes?.join(' ')).toContain('.0')
  })

  test('muse-web requires the hatch cookie set', () => {
    const guide = getCookieGuide('muse-web')!
    expect(guide.kind).toBe('header')
    expect(guide.required).toEqual(['hatch_sess', 'hatch_gw', 'hatch_vml', 'hatch_native_auth_device'])
  })

  test('deepseek-web and zai-web are Local Storage tokens, pasted bare', () => {
    expect(getCookieGuide('deepseek-web')).toMatchObject({ kind: 'storage', required: ['userToken'] })
    expect(getCookieGuide('zai-web')).toMatchObject({ kind: 'storage', required: ['token'] })
    expect(getCookieGuide('kimi-web')).toMatchObject({ kind: 'storage', required: ['access_token'] })
  })

  test('grok-web and yuanbao-web keep their optional cookies', () => {
    expect(getCookieGuide('grok-web')!.optional).toEqual(['cf_clearance'])
    expect(getCookieGuide('yuanbao-web')!.optional).toEqual(['hy_source'])
    expect(getCookieGuide('yuanbao-web')!.required).toEqual(['hy_user', 'hy_token'])
  })

  test('returned guides are copies — mutating one does not corrupt the table', () => {
    const first = getCookieGuide('claude-web')!
    first.required.push('forged')
    expect(getCookieGuide('claude-web')!.required).toEqual(['sessionKey'])
  })
})
