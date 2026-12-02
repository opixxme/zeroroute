// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig } from 'vite'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const appVersion = (() => {
  try {
    return fs.readFileSync(path.resolve(__dirname, '../VERSION'), 'utf-8').trim()
  } catch {
    return ''
  }
})()

export default defineConfig({
  define: {
    __APP_VERSION__: JSON.stringify(appVersion),
  },
  build: {
    rollupOptions: {
      output: {
        // O-3 (upstream 6a9a2addd62f): Svelte and Tailwind land in one vendor
        // chunk so the app's own changes stop invalidating the framework
        // cache entry.
        manualChunks(id: string) {
          if (id.includes('/node_modules/svelte/') || id.includes('/node_modules/@tailwindcss/')) {
            return 'vendor'
          }
          return undefined
        },
      },
    },
  },
  plugins: [svelte(), tailwindcss()],
  /* via shadcn-svelte (MIT): $lib alias required by the shadcn-svelte Vite install */
  resolve: {
    alias: {
      $lib: path.resolve(__dirname, './src/lib'),
    },
  },
  server: {
    proxy: {
      '/api': 'http://localhost:20128',
      '/v1': 'http://localhost:20128',
      '/usage': 'http://localhost:20128',
      '/translator': 'http://localhost:20128',
      '/debug': 'http://localhost:20128',
      '/admin': 'http://localhost:20128',
    },
  },
})
