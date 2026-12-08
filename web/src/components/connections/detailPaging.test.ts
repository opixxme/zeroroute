import { describe, expect, test } from 'bun:test'
import { connectionPageQuery, createLatestDetailRequest } from './detailPaging'

const deferred = <T>() => Promise.withResolvers<T>()
describe('provider detail backend paging', () => {
  test('sends provider, page, status direction and unmodified search to the server', () => {
    const query = new URLSearchParams(connectionPageQuery('custom/a&b', 42, 'inactive-first', 'mail+tag@example.com / quota'))
    expect(Object.fromEntries(query)).toEqual({
      provider: 'custom/a&b', page: '42', pageSize: '50', sort: 'inactive-first', search: 'mail+tag@example.com / quota',
    })
  })

  test('new navigation aborts the previous request and rejects a late old-page response', async () => {
    const request = createLatestDetailRequest()
    const previous = deferred<string>()
    let previousSignal!: AbortSignal
    const oldPage = request.run((signal) => { previousSignal = signal; return previous.promise })
    const nextPage = request.run(async () => 'provider B page 2')
    expect(previousSignal.aborted).toBe(true)
    expect(await nextPage).toBe('provider B page 2')
    previous.resolve('provider A page 1')
    expect(await oldPage).toBeUndefined()
  })

  test('dispose invalidates even a fetch implementation that ignores cancellation', async () => {
    const request = createLatestDetailRequest()
    const previous = deferred<string>()
    const pending = request.run(() => previous.promise)
    request.cancel()
    previous.resolve('disposed provider')
    expect(await pending).toBeUndefined()
  })

  test('late failure cannot overwrite the current page error state', async () => {
    const request = createLatestDetailRequest()
    const previous = deferred<string>()
    const pending = request.run(() => previous.promise)
    expect(await request.run(async () => 'current page')).toBe('current page')
    previous.reject(new Error('previous provider failed'))
    expect(await pending).toBeUndefined()
    await expect(request.run(async () => { throw new Error('current request failed') })).rejects.toThrow('current request failed')
  })
})
