// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import { describe, expect, it } from 'bun:test'
import { parseEmbeddingDimensions, truncateEmbeddingResponse, videoUrlFromResponse } from './mediaResponse'

describe('videoUrlFromResponse', () => {
  const cases: Array<{ name: string; input: unknown; expected: string | null }> = [
    { name: 'data[0].url', input: { data: [{ url: 'https://cdn.example/v.mp4' }] }, expected: 'https://cdn.example/v.mp4' },
    { name: 'video.url wins over data[0].url', input: { video: { url: 'https://cdn.example/a.mp4' }, data: [{ url: 'https://cdn.example/b.mp4' }] }, expected: 'https://cdn.example/a.mp4' },
    { name: 'video without url falls back to data[0].url', input: { video: {}, data: [{ url: 'https://cdn.example/b.mp4' }] }, expected: 'https://cdn.example/b.mp4' },
    { name: 'empty data array', input: { data: [] }, expected: null },
    { name: 'no url anywhere', input: { data: [{ b64_json: 'AAAA' }] }, expected: null },
    { name: 'error body', input: { error: { message: 'nope' } }, expected: null },
    { name: 'null input', input: null, expected: null },
    { name: 'string input', input: 'https://cdn.example/v.mp4', expected: null },
  ]
  for (const c of cases) {
    it(c.name, () => {
      expect(videoUrlFromResponse(c.input)).toBe(c.expected)
    })
  }
})

describe('truncateEmbeddingResponse', () => {
  it('cuts a long vector to 4 values plus a dims marker', () => {
    const input = {
      object: 'list',
      data: [{ object: 'embedding', index: 0, embedding: [0.0023014, -0.0192124, 0.0048155, -0.0312491, 0.5, -0.25] }],
      model: 'text-embedding-3-small',
    }
    expect(truncateEmbeddingResponse(input)).toEqual({
      object: 'list',
      data: [{ object: 'embedding', index: 0, embedding: [0.002301, -0.019212, 0.004816, -0.031249, '... (6 dims)'] }],
      model: 'text-embedding-3-small',
    })
  })

  it('leaves a 4-value vector untouched', () => {
    const input = { data: [{ embedding: [0.1, 0.2, 0.3, 0.4] }] }
    expect(truncateEmbeddingResponse(input)).toEqual(input)
  })

  it('leaves a short vector untouched', () => {
    const input = { data: [{ embedding: [0.1, 0.2] }] }
    expect(truncateEmbeddingResponse(input)).toEqual(input)
  })

  it('truncates every entry in a multi-input response', () => {
    const input = { data: [{ embedding: [1, 2, 3, 4, 5] }, { embedding: [1, 2, 3, 4, 5, 6, 7] }] }
    const out = truncateEmbeddingResponse(input) as { data: Array<{ embedding: unknown[] }> }
    expect(out.data[0].embedding).toEqual([1, 2, 3, 4, '... (5 dims)'])
    expect(out.data[1].embedding).toEqual([1, 2, 3, 4, '... (7 dims)'])
  })

  it('passes through responses without a data array', () => {
    expect(truncateEmbeddingResponse({ error: 'boom' })).toEqual({ error: 'boom' })
    expect(truncateEmbeddingResponse(null)).toBeNull()
    expect(truncateEmbeddingResponse('text')).toBe('text')
  })

  it('does not mutate the input', () => {
    const input = { data: [{ embedding: [1, 2, 3, 4, 5, 6] }] }
    truncateEmbeddingResponse(input)
    expect(input.data[0].embedding).toEqual([1, 2, 3, 4, 5, 6])
  })
})

describe('parseEmbeddingDimensions', () => {
  // Strings are what a text input yields; numbers are what Svelte's
  // bind:value on a type="number" input yields (NaN when cleared).
  const cases: Array<{ name: string; input: unknown; expected: number | undefined }> = [
    { name: 'plain integer', input: '512', expected: 512 },
    { name: 'surrounding whitespace', input: ' 1024 ', expected: 1024 },
    { name: 'empty leaves the field out', input: '', expected: undefined },
    { name: 'blank leaves the field out', input: '   ', expected: undefined },
    { name: 'zero leaves the field out', input: '0', expected: undefined },
    { name: 'negative leaves the field out', input: '-3', expected: undefined },
    { name: 'non-numeric leaves the field out', input: 'abc', expected: undefined },
    { name: 'NaN leaves the field out', input: 'NaN', expected: undefined },
    { name: 'number input value', input: 512, expected: 512 },
    { name: 'number zero leaves the field out', input: 0, expected: undefined },
    { name: 'number NaN (cleared input) leaves the field out', input: NaN, expected: undefined },
    { name: 'null leaves the field out', input: null, expected: undefined },
    { name: 'undefined leaves the field out', input: undefined, expected: undefined },
  ]
  for (const c of cases) {
    it(c.name, () => {
      expect(parseEmbeddingDimensions(c.input)).toBe(c.expected)
    })
  }
})
