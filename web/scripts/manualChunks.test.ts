// ZRouterX — O-1 test ported from yanstd888/9routerx 6a9a2ad
import assert from 'node:assert'
import { describe, it } from 'node:test'
import config from '../vite.config'

describe('vite build chunking', () => {
  it('splits the Svelte runtime and Tailwind plugin out of the app chunk', () => {
    const build = (config as { build?: { rollupOptions?: { output?: { manualChunks?: unknown } } } }).build
    assert.ok(build, 'vite config must declare a build block')
    const manualChunks = build?.rollupOptions?.output?.manualChunks
    assert.equal(typeof manualChunks, 'function', 'manualChunks must be a function')
    const fn = manualChunks as (id: string) => string | undefined
    assert.equal(fn('/node_modules/svelte/src/runtime/index.js'), 'vendor')
    assert.equal(fn('/node_modules/@tailwindcss/vite/dist/index.js'), 'vendor')
    assert.equal(fn('/src/lib/models.ts'), undefined)
  })
})
