// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// Guards the cookies-JSON import: the three accepted shapes, per-provider
// extraction, the missing-primary block, and collision-free naming. Values
// below are fake; no real credential is ever pasted in a test.
import assert from 'node:assert'
import { describe, it } from 'node:test'
import { assignJsonAccountNames, parseCookiesJson, planJsonAccounts } from './cookies-json'

const GEMINI_SET = JSON.stringify([
  { name: '__Secure-1PSID', value: 'fake-1psid', domain: '.google.com', path: '/' },
  { name: '__Secure-1PSIDTS', value: 'fake-1psidts', domain: '.google.com' },
  { name: 'SAPISID', value: 'fake-sapisid', domain: '.google.com' },
])

describe('parseCookiesJson: shapes', () => {
  it('array of cookie objects is one set, extra fields ignored', () => {
    const { sets, error } = parseCookiesJson(GEMINI_SET)
    assert.strictEqual(error, undefined)
    assert.strictEqual(sets.length, 1)
    assert.deepStrictEqual(
      sets[0].entries.map((e) => e.name),
      ['__Secure-1PSID', '__Secure-1PSIDTS', 'SAPISID']
    )
  })

  it('name-to-value map is one set, "name" key is the account name', () => {
    const { sets } = parseCookiesJson('{"__Secure-1PSID": "fake-1psid", "name": "My account"}')
    assert.strictEqual(sets.length, 1)
    assert.strictEqual(sets[0].name, 'My account')
    assert.deepStrictEqual(sets[0].entries, [{ name: '__Secure-1PSID', value: 'fake-1psid' }])
  })

  it('array of sets is one account per element', () => {
    const { sets } = parseCookiesJson(
      JSON.stringify([
        { '__Secure-1PSID': 'fake-a', name: 'First' },
        [{ name: '__Secure-1PSID', value: 'fake-b' }],
      ])
    )
    assert.strictEqual(sets.length, 2)
    assert.strictEqual(sets[0].name, 'First')
    assert.strictEqual(sets[1].name, undefined)
  })

  it('{"cookies": [...]} wrapper is unwrapped', () => {
    const { sets } = parseCookiesJson(JSON.stringify({ cookies: JSON.parse(GEMINI_SET) }))
    assert.strictEqual(sets.length, 1)
    assert.strictEqual(sets[0].entries.length, 3)
  })

  it('a single {"name","value"} object is one cookie, not a map', () => {
    const { sets } = parseCookiesJson('{"name": "__Secure-1PSID", "value": "fake-1psid", "domain": ".google.com"}')
    assert.strictEqual(sets.length, 1)
    assert.deepStrictEqual(sets[0].entries, [{ name: '__Secure-1PSID', value: 'fake-1psid' }])
  })

  it('empty and blank input parses to no sets', () => {
    assert.deepStrictEqual(parseCookiesJson(''), { sets: [] })
    assert.deepStrictEqual(parseCookiesJson('   '), { sets: [] })
    assert.deepStrictEqual(parseCookiesJson('[]'), { sets: [] })
    const empty = parseCookiesJson('{}')
    assert.strictEqual(empty.sets.length, 1)
    assert.deepStrictEqual(empty.sets[0].entries, [])
  })

  it('malformed JSON is an error code, never quoting the paste', () => {
    const { sets, error } = parseCookiesJson('{not json __Secure-1PSID=fake-secret')
    assert.deepStrictEqual(sets, [])
    assert.strictEqual(error, 'invalid-json')
  })

  it('oversize paste is rejected without parsing', () => {
    const { sets, error } = parseCookiesJson('[' + ' '.repeat(5_000_001) + ']')
    assert.deepStrictEqual(sets, [])
    assert.strictEqual(error, 'too-large')
  })

  it('non-string values are skipped', () => {
    const { sets } = parseCookiesJson('{"__Secure-1PSID": "fake-1psid", "expirationDate": 1799999999}')
    assert.deepStrictEqual(sets[0].entries, [{ name: '__Secure-1PSID', value: 'fake-1psid' }])
  })
})

describe('planJsonAccounts: gemini-web', () => {
  it('stores the combined header, extras dropped', () => {
    const { sets } = parseCookiesJson(GEMINI_SET)
    const [plan] = planJsonAccounts(sets, 'gemini-web', [])
    assert.strictEqual(plan.blocked, false)
    assert.strictEqual(plan.apiKey, '__Secure-1PSID=fake-1psid; __Secure-1PSIDTS=fake-1psidts')
    assert.deepStrictEqual(plan.found, ['__Secure-1PSID', '__Secure-1PSIDTS'])
    assert.deepStrictEqual(plan.missing, [])
    assert.strictEqual(plan.name, 'Key 1')
  })

  it('primary only is allowed, secondary listed as missing', () => {
    const { sets } = parseCookiesJson('[{"name": "__Secure-1PSID", "value": "fake-1psid"}]')
    const [plan] = planJsonAccounts(sets, 'gemini-web', [])
    assert.strictEqual(plan.blocked, false)
    assert.strictEqual(plan.apiKey, '__Secure-1PSID=fake-1psid')
    assert.deepStrictEqual(plan.missing, ['__Secure-1PSIDTS'])
  })

  it('missing primary blocks with a reason', () => {
    const { sets } = parseCookiesJson('[{"name": "__Secure-1PSIDTS", "value": "fake-ts"}]')
    const [plan] = planJsonAccounts(sets, 'gemini-web', [])
    assert.strictEqual(plan.blocked, true)
    assert.strictEqual(plan.reason, 'missing-primary')
    assert.deepStrictEqual(plan.missing, ['__Secure-1PSID'])
    assert.strictEqual(plan.apiKey, '')
  })

  it('lookup is case-insensitive, stored name is canonical', () => {
    const { sets } = parseCookiesJson('[{"name": "__secure-1psid", "value": "fake-1psid"}]')
    const [plan] = planJsonAccounts(sets, 'gemini-web', [])
    assert.strictEqual(plan.blocked, false)
    assert.strictEqual(plan.apiKey, '__Secure-1PSID=fake-1psid')
  })
})

describe('planJsonAccounts: grok-web', () => {
  it('cf_clearance is folded into the stored credential', () => {
    const { sets } = parseCookiesJson(
      '[{"name": "sso", "value": "fake-sso"}, {"name": "sso-rw", "value": "fake-rw"}, {"name": "cf_clearance", "value": "fake-cf"}]'
    )
    const [plan] = planJsonAccounts(sets, 'grok-web', [])
    assert.strictEqual(plan.blocked, false)
    assert.ok(plan.apiKey.includes('sso=fake-sso'))
    assert.ok(plan.apiKey.includes('sso-rw=fake-rw'))
    assert.ok(plan.apiKey.includes('cf_clearance=fake-cf'))
  })

  it('sso alone is allowed', () => {
    const { sets } = parseCookiesJson('[{"name": "sso", "value": "fake-sso"}]')
    const [plan] = planJsonAccounts(sets, 'grok-web', [])
    assert.strictEqual(plan.blocked, false)
    assert.strictEqual(plan.apiKey, 'sso=fake-sso')
  })
})

describe('planJsonAccounts: single-cookie providers', () => {
  it('claude-web stores the labelled sessionKey pair', () => {
    const { sets } = parseCookiesJson('[{"name": "sessionKey", "value": "fake-sk"}]')
    const [plan] = planJsonAccounts(sets, 'claude-web', [])
    assert.strictEqual(plan.apiKey, 'sessionKey=fake-sk')
    assert.strictEqual(plan.blocked, false)
  })

  it('perplexity-web stores the labelled session token', () => {
    const { sets } = parseCookiesJson('{"__Secure-next-auth.session-token": "fake-token"}')
    const [plan] = planJsonAccounts(sets, 'perplexity-web', [])
    assert.strictEqual(plan.apiKey, '__Secure-next-auth.session-token=fake-token')
    assert.strictEqual(plan.blocked, false)
  })

  it('muse-web stores the bare BDUSS value', () => {
    const { sets } = parseCookiesJson('[{"name": "BDUSS", "value": "fake-bduss"}]')
    const [plan] = planJsonAccounts(sets, 'muse-web', [])
    assert.strictEqual(plan.apiKey, 'fake-bduss')
    assert.strictEqual(plan.blocked, false)
  })

  it('arena-ai accepts either token or evaluation_session', () => {
    const { sets } = parseCookiesJson('[{"name": "evaluation_session", "value": "fake-eval"}]')
    const [plan] = planJsonAccounts(sets, 'arena-ai', [])
    assert.strictEqual(plan.apiKey, 'fake-eval')
    assert.strictEqual(plan.blocked, false)
  })

  it('zai-web stores the bare token', () => {
    const { sets } = parseCookiesJson('{"token": "fake-zai-token"}')
    const [plan] = planJsonAccounts(sets, 'zai-web', [])
    assert.strictEqual(plan.apiKey, 'fake-zai-token')
    assert.strictEqual(plan.blocked, false)
  })
})

describe('planJsonAccounts: passthrough and deepseek-web', () => {
  it('uc-web stores the whole header', () => {
    const { sets } = parseCookiesJson('[{"name": "__client", "value": "fake-client"}, {"name": "other", "value": "x"}]')
    const [plan] = planJsonAccounts(sets, 'uc-web', [])
    assert.strictEqual(plan.apiKey, '__client=fake-client; other=x')
    assert.strictEqual(plan.blocked, false)
  })

  it('notion-web blocks without token_v2', () => {
    const { sets } = parseCookiesJson('[{"name": "other", "value": "x"}]')
    const [plan] = planJsonAccounts(sets, 'notion-web', [])
    assert.strictEqual(plan.blocked, true)
    assert.strictEqual(plan.reason, 'missing-primary')
  })

  it('empty set blocks with no-cookies', () => {
    const { sets } = parseCookiesJson('{"name": "Empty"}')
    const [plan] = planJsonAccounts(sets, 'copilot-web', [])
    assert.strictEqual(plan.blocked, true)
    assert.strictEqual(plan.reason, 'no-cookies')
  })

  it('deepseek-web stores userToken and the WAF cookie separately', () => {
    const { sets } = parseCookiesJson(
      '{"userToken": "fake-token", "ds_session_id": "fake-ds", "aws-waf-token": "fake-waf"}'
    )
    const [plan] = planJsonAccounts(sets, 'deepseek-web', [])
    assert.strictEqual(plan.blocked, false)
    assert.strictEqual(plan.apiKey, 'fake-token')
    assert.deepStrictEqual(plan.providerSpecificData, {
      deepSeekCookie: 'ds_session_id=fake-ds; aws-waf-token=fake-waf',
    })
  })

  it('deepseek-web blocks without userToken', () => {
    const { sets } = parseCookiesJson('[{"name": "ds_session_id", "value": "fake-ds"}]')
    const [plan] = planJsonAccounts(sets, 'deepseek-web', [])
    assert.strictEqual(plan.blocked, true)
    assert.strictEqual(plan.reason, 'missing-usertoken')
  })
})

describe('assignJsonAccountNames: gap-fill', () => {
  it('uses Key 1..N and the set name when present', () => {
    const names = assignJsonAccountNames([undefined, 'My account', undefined], [])
    assert.deepStrictEqual(names, ['Key 1', 'My account 1', 'Key 2'])
  })

  it('never reuses an existing name', () => {
    const names = assignJsonAccountNames([undefined, 'Key', 'Prod'], ['Key 1', 'Key 2', 'Prod 1'])
    assert.deepStrictEqual(names, ['Key 3', 'Key 4', 'Prod 2'])
  })

  it('trims names and falls back to Key', () => {
    assert.deepStrictEqual(assignJsonAccountNames(['  ', undefined], []), ['Key 1', 'Key 2'])
  })
})

describe('planJsonAccounts: multi-account', () => {
  it('plans one account per set with gap-filled names', () => {
    const { sets } = parseCookiesJson(
      JSON.stringify([
        { '__Secure-1PSID': 'fake-a', name: 'First' },
        [{ name: '__Secure-1PSID', value: 'fake-b' }],
        [{ name: 'other', value: 'x' }],
      ])
    )
    const plans = planJsonAccounts(sets, 'gemini-web', ['Key 1'])
    assert.deepStrictEqual(plans.map((p) => p.name), ['First 1', 'Key 2', 'Key 3'])
    assert.deepStrictEqual(plans.map((p) => p.blocked), [false, false, true])
  })

  it('unknown provider plans nothing', () => {
    const { sets } = parseCookiesJson(GEMINI_SET)
    assert.deepStrictEqual(planJsonAccounts(sets, 'openai', []), [])
  })
})
