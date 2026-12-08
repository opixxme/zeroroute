import type { ConnectionSortDirection } from './connectionSort'

export function connectionPageQuery(provider: string, page: number, sort: ConnectionSortDirection, search: string): string {
  return new URLSearchParams({ provider, page: String(page), pageSize: '50', sort, search }).toString()
}

/** Abort old work and discard even an abort-insensitive response after replacement. */
export function createLatestDetailRequest() {
  let current: AbortController | undefined
  return {
    cancel() {
      current?.abort()
      current = undefined
    },
    async run<T>(request: (signal: AbortSignal) => Promise<T>): Promise<T | undefined> {
      current?.abort()
      const controller = new AbortController()
      current = controller
      try {
        const result = await request(controller.signal)
        return current === controller && !controller.signal.aborted ? result : undefined
      } catch (error) {
        if (current !== controller || controller.signal.aborted) return undefined
        throw error
      }
    },
  }
}
