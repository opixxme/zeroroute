// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
/**
 * Bounded worker-pool sweep for the Custom Providers "Test All" button.
 *
 * The first version probed one connection at a time with a 1s pause between
 * probes, so 969 custom connections needed ~16 minutes of wall time before
 * the probes themselves were counted — and one slow probe (the backend allows
 * up to 15s per probe) froze the whole queue, which read as "just loading".
 *
 * The sweep now runs a small pool of workers against a shared queue:
 * - SWEEP_WORKERS = 6. Six is the browser's per-origin connection
 *   ceiling (Chrome/Firefox allow ~6 concurrent fetches to one host), so
 *   more workers would only queue inside the browser anyway; six also keeps
 *   the gateway-side load bounded, since each probe is one upstream call
 *   plus one SQLite testStatus write-back.
 * - SWEEP_DELAY_MS = 200. A short per-worker pause between probes
 *   keeps the sweep gentle on upstreams without dominating the runtime the
 *   way the old 1s pause did.
 * - SWEEP_TIMEOUT_MS = 20000. Client-side cap per probe, 5s above the
 *   backend's 15s probe timeout (internal/handlers/dashboard/
 *   connection_probe.go, connectionProbeTimeout), so the server almost always
 *   answers first and the cap only cuts a fetch that truly hangs.
 *
 * A probe that rejects or throws counts as failed and never stalls the other
 * workers. Stop is cooperative: workers check shouldStop before starting a
 * new probe, so no new probe starts after Stop — the ones already in flight
 * finish (bounded by the timeout above) and their results still count,
 * unless the caller aborts them mid-flight: an AbortError raised while
 * stopping carries no verdict and is not counted at all.
 */

export const SWEEP_WORKERS = 6
export const SWEEP_DELAY_MS = 200
export const SWEEP_TIMEOUT_MS = 20000

/**
 * Usage fetches on the provider detail page run at half the browser's
 * per-origin connection ceiling (Chrome/Firefox allow ~6 concurrent fetches
 * to one host): three usage fetches in flight still leave three connections
 * for whatever the operator does next — a rotate's PUTs, a probe — so a
 * 950-row usage drain can no longer starve user actions behind it. The
 * drain itself only gets slower (rows fill in progressively either way);
 * the actions stop waiting on it.
 */
export const USAGE_WORKERS = 3

export interface SweepProgress {
  completed: number
  passed: number
  failed: number
}

export interface SweepResult extends SweepProgress {
  total: number
  stopped: boolean
}

export interface BoundedSweepOptions {
  /** How many probes run at once. Defaults to SWEEP_WORKERS. */
  workers?: number
  /** Pause each worker takes between probes. Defaults to SWEEP_DELAY_MS. */
  delayMs?: number
  /** True once the operator pressed Stop; checked before every new probe. */
  shouldStop?: () => boolean
  /** Called after every probe settles, with the running counts. */
  onProgress?: (progress: SweepProgress) => void
  /** Test hook: lets a test observe the live concurrency. Defaults to a no-op. */
  onProbeStart?: (inFlight: number) => void
  /** Test hook: lets a test drive the clock instead of real timers. */
  sleep?: (ms: number) => Promise<void>
}

const defaultSleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms))

/** True for a fetch the operator's Stop (or a timeout) aborted. */
export function isAbortError(err: unknown): boolean {
  return (
    typeof err === 'object' &&
    err !== null &&
    (err as { name?: unknown }).name === 'AbortError'
  )
}

/**
 * Probe every item with at most `workers` probes in flight. The result
 * always accounts for every item the sweep started: `completed` only counts
 * probes that settled, and `stopped` reports whether the run ended early.
 */
export async function runBoundedSweep<T>(
  items: T[],
  probe: (item: T) => Promise<boolean>,
  options: BoundedSweepOptions = {},
): Promise<SweepResult> {
  const workers = Math.max(1, options.workers ?? SWEEP_WORKERS)
  const delayMs = options.delayMs ?? SWEEP_DELAY_MS
  const shouldStop = options.shouldStop ?? (() => false)
  const onProgress = options.onProgress ?? (() => {})
  const onProbeStart = options.onProbeStart ?? (() => {})
  const sleep = options.sleep ?? defaultSleep

  let next = 0
  let inFlight = 0
  let completed = 0
  let passed = 0
  let failed = 0

  async function worker(): Promise<void> {
    for (;;) {
      if (shouldStop()) return
      const index = next
      next += 1
      if (index >= items.length) return
      inFlight += 1
      onProbeStart(inFlight)
      let counted = false
      try {
        if (await probe(items[index])) passed += 1
        else failed += 1
        counted = true
      } catch (err) {
        // A probe aborted by Stop never got a verdict: it counts as neither
        // passed nor failed, and does not advance the completed count. Any
        // other rejection — including a probe that hit its own timeout — is
        // a failed connection, not a reason to stop the sweep or stall the
        // other workers.
        if (isAbortError(err) && shouldStop()) {
          counted = false
        } else {
          failed += 1
          counted = true
        }
      } finally {
        inFlight -= 1
      }
      if (counted) {
        completed += 1
        onProgress({ completed, passed, failed })
      }
      if (delayMs > 0 && !shouldStop() && next < items.length) {
        await sleep(delayMs)
      }
    }
  }

  await Promise.all(
    Array.from({ length: Math.min(workers, items.length) }, () => worker()),
  )
  // Stopped means the run ended early: a Stop pressed after the last probe
  // settled is not a stopped run, it is a finished one.
  return { total: items.length, completed, passed, failed, stopped: shouldStop() && completed < items.length }
}
