// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
/**
 * Pure response helpers for the media provider Example panel, ported from
 * 9Router's media provider detail page (its generic example card and its
 * dedicated embedding card).
 *
 * 9Router stores the test response parsed and renders the <pre> from it:
 * image/video kinds get a rich preview above the JSON, and the embedding
 * kind truncates each vector so a 3072-float answer does not drown the page.
 * These helpers are the display half of that; the request half lives in
 * MediaProviderDetail.svelte.
 */

/**
 * The video URL 9Router previews: `response.video?.url`, else the first
 * `data[0].url`. Null when the response carries no playable URL.
 */
export function videoUrlFromResponse(json: unknown): string | null {
  if (typeof json !== 'object' || json === null) return null
  const obj = json as { video?: unknown; data?: unknown }
  if (typeof obj.video === 'object' && obj.video !== null) {
    const url = (obj.video as { url?: unknown }).url
    if (typeof url === 'string' && url) return url
  }
  if (Array.isArray(obj.data) && obj.data.length > 0) {
    const first = obj.data[0] as { url?: unknown }
    if (typeof first === 'object' && first !== null && typeof first.url === 'string' && first.url) {
      return first.url
    }
  }
  return null
}

/**
 * 9Router's embedding display rule: a vector longer than 4 values is cut to
 * its first 4 (each rounded to 6 decimals) plus a `"... (N dims)"` marker.
 * The input is never mutated — the display works on a JSON round-tripped
 * copy, exactly as upstream does.
 */
export function truncateEmbeddingResponse(json: unknown): unknown {
  if (typeof json !== 'object' || json === null) return json
  const copy = JSON.parse(JSON.stringify(json)) as { data?: unknown }
  if (!Array.isArray(copy.data)) return copy
  for (const entry of copy.data) {
    if (typeof entry !== 'object' || entry === null) continue
    const embedding = (entry as { embedding?: unknown }).embedding
    if (!Array.isArray(embedding) || embedding.length <= 4) continue
    const dims = embedding.length
    const firstFour = embedding.slice(0, 4).map((v) => {
      const n = typeof v === 'number' ? v : Number(v)
      return Number.isFinite(n) ? parseFloat(n.toFixed(6)) : v
    })
    ;(entry as { embedding: unknown[] }).embedding = [...firstFour, `... (${dims} dims)`]
  }
  return copy
}

/**
 * The embedding `dimensions` request field: 9Router sends it only when the
 * operator typed a finite number greater than zero; an empty, zero, negative
 * or non-numeric value leaves the field out entirely.
 *
 * Takes `unknown` on purpose: the input is `type="number"`, and Svelte's
 * `bind:value` on a number input hands back a *number* (NaN when cleared),
 * not the string the state was declared with — a string-only signature threw
 * `e.trim is not a function` on the first keystroke and froze the panel.
 */
export function parseEmbeddingDimensions(value: unknown): number | undefined {
  if (typeof value === 'number') {
    return Number.isFinite(value) && value > 0 ? value : undefined
  }
  if (typeof value !== 'string' || !value.trim()) return undefined
  const n = Number(value)
  if (!Number.isFinite(n) || n <= 0) return undefined
  return n
}
