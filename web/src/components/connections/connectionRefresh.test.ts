import { describe, expect, test } from 'bun:test'
import { createConnectionRefresh, type ConnectionSnapshot } from './connectionRefresh'

function snapshot(count: number, id = 'account'): ConnectionSnapshot {
  return {
    summary: { groups: [{ provider: id, authType: 'apikey', total: count, activeCount: count, connected: count, errorCount: 0, noKeyCount: 0, allDisabled: false }], health: { total: count, alive: count, dead: 0, noKey: 0 } },
    providerNodes: [],
  }
}

describe('connection snapshot refresh', () => {
  test('shares simultaneous navigation/poll reads and reuses a fresh small snapshot', async () => {
    const first = Promise.withResolvers<ConnectionSnapshot>()
    const applied: ConnectionSnapshot[] = []
    let calls = 0
    let clock = 0
    const refresh = createConnectionRefresh(() => {
      calls++
      return calls === 1 ? first.promise : Promise.resolve(snapshot(1, 'new'))
    }, (value) => applied.push(value), () => clock)
    const a = refresh.refresh()
    const b = refresh.refresh()
    expect(calls).toBe(1)
    first.resolve(snapshot(1))
    await Promise.all([a, b])
    await refresh.refresh()
    expect(calls).toBe(1)
    clock = 9999
    await refresh.refresh()
    expect(calls).toBe(1)
    clock = 10000
    await refresh.refresh()
    expect(calls).toBe(2)
    expect(applied.length).toBe(2)
  })

  test('keeps the 30-second interval for inventories over 1000 accounts', async () => {
    let calls = 0
    let clock = 100
    const refresh = createConnectionRefresh(async () => {
      calls++
      return snapshot(1001)
    }, () => {}, () => clock)
    await refresh.refresh()
    clock = 30099
    await refresh.refresh()
    expect(calls).toBe(1)
    clock = 30100
    await refresh.refresh()
    expect(calls).toBe(2)
  })

  test('mutation refresh bypasses freshness and does not publish a pre-mutation in-flight response', async () => {
    const before = Promise.withResolvers<ConnectionSnapshot>()
    const after = snapshot(1, 'after-mutation')
    const applied: ConnectionSnapshot[] = []
    let calls = 0
    const refresh = createConnectionRefresh(() => {
      calls++
      return calls === 1 ? before.promise : Promise.resolve(after)
    }, (value) => applied.push(value))
    const navigation = refresh.refresh()
    const mutationA = refresh.refresh(true)
    const mutationB = refresh.refresh(true)
    expect(calls).toBe(1)
    before.resolve(snapshot(1, 'before-mutation'))
    await Promise.all([navigation, mutationA, mutationB])
    expect(calls).toBe(2)
    expect(applied).toEqual([after])
    await refresh.refresh(true)
    expect(calls).toBe(3)
  })

  test('a failed read is retryable and does not make the old snapshot fresh', async () => {
    let clock = 0
    let calls = 0
    const applied: ConnectionSnapshot[] = []
    const refresh = createConnectionRefresh(async () => {
      calls++
      if (calls === 2) throw new Error('offline')
      return snapshot(1)
    }, (value) => applied.push(value), () => clock)
    await refresh.refresh()
    clock = 10000
    await expect(refresh.refresh()).rejects.toThrow('offline')
    await refresh.refresh()
    expect(calls).toBe(3)
    expect(applied.length).toBe(2)
  })

  test('a queued mutation refresh still runs when the older read fails', async () => {
    const before = Promise.withResolvers<ConnectionSnapshot>()
    let calls = 0
    const applied: ConnectionSnapshot[] = []
    const refresh = createConnectionRefresh(() => {
      calls++
      return calls === 1 ? before.promise : Promise.resolve(snapshot(1, 'new'))
    }, (value) => applied.push(value))
    const navigation = refresh.refresh().catch(() => {})
    const mutation = refresh.refresh(true)
    before.reject(new Error('old read failed'))
    await Promise.all([navigation, mutation])
    expect(calls).toBe(2)
    expect(applied[0]?.summary.groups[0]?.provider).toBe('new')
  })

  test('logout clears freshness and ignores responses and joiners from the previous session', async () => {
    const oldSession = Promise.withResolvers<ConnectionSnapshot>()
    const newSession = Promise.withResolvers<ConnectionSnapshot>()
    const applied: ConnectionSnapshot[] = []
    let calls = 0
    const refresh = createConnectionRefresh(() => {
      calls++
      return calls === 1 ? oldSession.promise : newSession.promise
    }, (value) => applied.push(value))
    const oldRead = refresh.refresh()
    const oldJoiner = refresh.refresh()
    refresh.clear()
    const newRead = refresh.refresh()
    oldSession.resolve(snapshot(1, 'old-session'))
    await Promise.all([oldRead, oldJoiner])
    expect(applied).toEqual([])
    expect(calls).toBe(2)
    newSession.resolve(snapshot(1, 'new-session'))
    await newRead
    expect(applied[0]?.summary.groups[0]?.provider).toBe('new-session')
  })

  test('failed background polls retain 30-second attempt pacing for large inventories', async () => {
    let calls = 0
    let clock = 0
    const refresh = createConnectionRefresh(async () => {
      calls++
      if (calls === 2) throw new Error('offline')
      return snapshot(1001)
    }, () => {}, () => clock)
    await refresh.refresh()
    clock = 30000
    await expect(refresh.poll()).rejects.toThrow('offline')
    clock = 40000
    await refresh.poll()
    expect(calls).toBe(2)
    clock = 60000
    await refresh.poll()
    expect(calls).toBe(3)
  })
})
