// 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, test } from 'bun:test'
import {
  SWEEP_DELAY_MS,
  SWEEP_TIMEOUT_MS,
  SWEEP_WORKERS,
  USAGE_WORKERS,
  runBoundedSweep,
} from './boundedSweep'

const wait = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms))

describe('runBoundedSweep', () => {
  test('probes run in parallel, bounded by the worker count', async () => {
    const items = Array.from({ length: 12 }, (_, i) => i)
    let maxInFlight = 0
    const started = performance.now()
    const result = await runBoundedSweep(
      items,
      async () => {
        await wait(100)
        return true
      },
      {
        workers: 4,
        delayMs: 0,
        onProbeStart: (inFlight) => {
          maxInFlight = Math.max(maxInFlight, inFlight)
        },
      },
    )
    const elapsed = performance.now() - started
    expect(result).toEqual({ total: 12, completed: 12, passed: 12, failed: 0, stopped: false })
    expect(maxInFlight).toBeLessThanOrEqual(4)
    expect(maxInFlight).toBeGreaterThan(1)
    // 12 x 100ms probes in 4 workers finish in ~300ms; sequential would
    // take ~1200ms. The bound is generous so a loaded CI box still passes.
    expect(elapsed).toBeLessThan(900)
  })

  test('a failing probe and a slow probe do not stall the other workers', async () => {
    const items = ['fast-ok', 'throws', 'slow', 'fast-fail', 'fast-ok-2']
    const result = await runBoundedSweep(
      items,
      async (item) => {
        if (item === 'throws') throw new Error('boom')
        if (item === 'slow') await wait(400)
        if (item === 'fast-fail') return false
        return true
      },
      { workers: 3, delayMs: 0 },
    )
    expect(result).toEqual({ total: 5, completed: 5, passed: 3, failed: 2, stopped: false })
  })

  test('stop prevents new probes from starting; in-flight probes still count', async () => {
    const items = Array.from({ length: 20 }, (_, i) => i)
    let stop = false
    let startedCount = 0
    const result = await runBoundedSweep(
      items,
      async () => {
        startedCount += 1
        await wait(50)
        return true
      },
      {
        workers: 2,
        delayMs: 0,
        shouldStop: () => stop,
        onProgress: ({ completed }) => {
          if (completed >= 4) stop = true
        },
      },
    )
    expect(result.stopped).toBe(true)
    expect(result.completed).toBeLessThan(20)
    // At most the two in-flight probes could start after the flag flipped.
    expect(startedCount).toBeLessThanOrEqual(result.completed + 2)
    expect(result.completed).toBe(result.passed + result.failed)
  })

  test('a stop pressed after the last probe settles is a finished run, not a stopped one', async () => {
    let stop = false
    const result = await runBoundedSweep([1, 2], async () => true, {
      workers: 2,
      delayMs: 0,
      shouldStop: () => stop,
      onProgress: ({ completed }) => {
        if (completed >= 2) stop = true
      },
    })
    expect(result.completed).toBe(2)
    expect(result.stopped).toBe(false)
  })

  test('progress callbacks report the running counts', async () => {
    const seen: number[] = []
    await runBoundedSweep([1, 2, 3], async () => true, {
      workers: 1,
      delayMs: 0,
      onProgress: ({ completed }) => {
        seen.push(completed)
      },
    })
    expect(seen).toEqual([1, 2, 3])
  })

  test('a probe aborted by Stop carries no verdict and is not counted', async () => {
    const abortError = () => {
      const err = new Error('aborted')
      err.name = 'AbortError'
      return err
    }
    // The probe itself flips the stop flag and then aborts, the way a real
    // Stop click aborts the in-flight fetch: the verdict never arrives.
    let stop = false
    const stoppedRun = await runBoundedSweep([1, 2, 3], async () => {
      stop = true
      throw abortError()
    }, {
      workers: 1,
      delayMs: 0,
      shouldStop: () => stop,
    })
    expect(stoppedRun).toEqual({ total: 3, completed: 0, passed: 0, failed: 0, stopped: true })

    const timeoutRun = await runBoundedSweep([1, 2], async () => {
      throw abortError()
    }, { workers: 1, delayMs: 0 })
    // Same AbortError, but nothing asked to stop: a probe that hit its own
    // timeout is a failed connection.
    expect(timeoutRun).toEqual({ total: 2, completed: 2, passed: 0, failed: 2, stopped: false })
  })

  test('defaults stay sane: 6 workers, short inter-probe delay, 20s probe cap', () => {
    expect(SWEEP_WORKERS).toBe(6)
    expect(SWEEP_DELAY_MS).toBeLessThanOrEqual(500)
    expect(SWEEP_TIMEOUT_MS).toBe(20000)
  })

  test('usage fetches stay below the browser connection ceiling', () => {
    // The detail page's usage drain must leave connections free for user
    // actions (a rotate's PUTs, a probe): at 6 it would occupy the whole
    // per-origin pool exactly like the unfettered loop it replaces.
    expect(USAGE_WORKERS).toBe(3)
    expect(USAGE_WORKERS).toBeLessThan(SWEEP_WORKERS)
  })
})
