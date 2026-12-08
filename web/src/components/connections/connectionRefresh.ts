import type { ConnectionSummary, ProviderNode } from '../../api/client'

export interface ConnectionSnapshot {
  summary: ConnectionSummary
  providerNodes: ProviderNode[]
}

/** Share navigation/poll reads, but never satisfy a mutation refresh with an older read. */
export function createConnectionRefresh(
  load: () => Promise<ConnectionSnapshot>,
  apply: (snapshot: ConnectionSnapshot) => void,
  now = Date.now,
) {
  let epoch = 0
  let revision = 0
  let appliedRevision = -1
  let completedAt = 0
  let attemptedAt: number | null = null
  let count = 0
  let pending: { promise: Promise<void>; revision: number } | null = null

  function refresh(force = false): Promise<void> {
    if (force) revision++
    const startedEpoch = epoch
    if (pending) {
      const current = pending
      return current.promise.then(
        () => startedEpoch === epoch ? refresh() : undefined,
        (error) => {
          if (startedEpoch !== epoch) return
          if (current.revision !== revision) return refresh()
          throw error
        },
      )
    }
    const refreshMs = count > 1000 ? 30000 : 10000
    if (appliedRevision === revision && now() - completedAt < refreshMs) return Promise.resolve()

    attemptedAt = now()
    const startedRevision = revision
    const promise = load().then((snapshot) => {
      if (startedEpoch !== epoch || startedRevision !== revision) return
      apply(snapshot)
      count = snapshot.summary.health.total
      completedAt = now()
      appliedRevision = startedRevision
    }).finally(() => {
      if (pending?.promise === promise) pending = null
    })
    pending = { promise, revision: startedRevision }
    return promise.then(() => {
      if (startedEpoch === epoch && appliedRevision !== revision) return refresh()
    })
  }

  function poll(): Promise<void> {
    // Background failures must not turn a large inventory's 30s poll into a
    // retry on every timer tick. Navigation/explicit refresh can still retry.
    const refreshMs = count > 1000 ? 30000 : 10000
    if (attemptedAt !== null && now() - attemptedAt < refreshMs) return Promise.resolve()
    return refresh()
  }

  function clear() {
    // An old session's in-flight response must not repopulate credential state.
    epoch++
    revision = 0
    appliedRevision = -1
    attemptedAt = null
    completedAt = 0
    count = 0
    pending = null
  }

  return { refresh, poll, clear }
}
