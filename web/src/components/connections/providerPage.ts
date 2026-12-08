const PROVIDERS_PAGE_SIZE = 20

/** Keep every matching provider reachable without mounting the entire catalog. */
export function providerPage<T>(providers: T[], requestedPage: number) {
  const pageCount = Math.max(1, Math.ceil(providers.length / PROVIDERS_PAGE_SIZE))
  const page = Math.max(1, Math.min(requestedPage, pageCount))
  return {
    page,
    pageCount,
    total: providers.length,
    items: providers.slice((page - 1) * PROVIDERS_PAGE_SIZE, page * PROVIDERS_PAGE_SIZE),
  }
}
