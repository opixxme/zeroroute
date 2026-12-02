// ZRouterX — offline regression for the dashboard Test buttons.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { api, getAuthHeaders } from '../src/api/client.ts'

test('dashboard probes do not present the stored engine key as operator auth', async () => {
  const originalFetch = globalThis.fetch
  const originalStorage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  const storage = new Map([['zrouterx_key', 'sk-offline-engine-fixture']])
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: key => storage.get(key) ?? null,
      setItem: (key, value) => storage.set(key, value),
      removeItem: key => storage.delete(key),
    },
  })
  const calls = []
  globalThis.fetch = async (input, init) => {
    const headers = new Headers(init?.headers)
    calls.push({ path: String(input), init, headers })
    // Mirrors RequireDashboardAuth on an open dashboard without a session:
    // an engine bearer is rejected; no credential is needed with login off.
    if (headers.has('Authorization')) {
      return Response.json({ error: { message: 'Operator credentials required' } }, { status: 403 })
    }
    return Response.json({ valid: true, ok: true })
  }
  try {
    assert.equal((await api.testConnection('account fixture')).valid, true)
    assert.equal((await api.testModel('fixture/model')).ok, true)
    assert.equal((await api.testModel('fixture/embed', 'embedding')).ok, true)
    assert.deepEqual(calls.map(call => call.path), [
      '/api/providers/account%20fixture/test', '/api/models/test', '/api/models/test',
    ])
    for (const { init, headers } of calls) {
      assert.equal(init.method, 'POST')
      assert.equal(headers.has('Authorization'), false)
      assert.equal(headers.get('Content-Type'), 'application/json')
      // Keep same-origin cookie authentication; do not forward a custom auth
      // option to fetch or suppress the browser's default session cookies.
      assert.equal(init.auth, undefined)
      assert.notEqual(init.credentials, 'omit')
    }
    assert.deepEqual(JSON.parse(calls[1].init.body), { model: 'fixture/model' })
    assert.deepEqual(JSON.parse(calls[2].init.body), { model: 'fixture/embed', kind: 'embedding' })
    assert.equal(storage.get('zrouterx_key'), 'sk-offline-engine-fixture')
    assert.equal(getAuthHeaders().Authorization, 'Bearer sk-offline-engine-fixture')
  } finally {
    globalThis.fetch = originalFetch
    if (originalStorage) Object.defineProperty(globalThis, 'localStorage', originalStorage)
    else delete globalThis.localStorage
  }
})

test('dashboard probes still surface authentication failures without retry', async () => {
  const originalFetch = globalThis.fetch
  let calls = 0
  globalThis.fetch = async () => {
    calls += 1
    return Response.json({ error: { message: 'dashboard session required' } }, { status: 401 })
  }
  try {
    await assert.rejects(api.testConnection('offline-fixture'), { status: 401 })
    await assert.rejects(api.testModel('fixture/model'), { status: 401 })
    assert.equal(calls, 2)
  } finally {
    globalThis.fetch = originalFetch
  }
})
