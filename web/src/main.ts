// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
// The Material Symbols font is declared in `src/index.css` and shipped from
// `src/assets`, not imported here. The npm package's stylesheet points at its
// own 3.9 MB variable font with every axis live; the vendored copy is the
// same font instanced down to the axes the UI pins (349 KB) and still carries
// every glyph, so no icon name can render as tofu.
import { mount } from 'svelte'
import App from './App.svelte'
import './index.css'
import { registerServiceWorker } from './lib/pwa'
import { applyThemePrefs } from './lib/themePrefs'

// Stored theme mode + accent go on <html> before the app mounts, so the
// first paint already uses them (index.html applied the same values
// pre-paint; this is the idempotent re-apply once the bundle runs).
applyThemePrefs()

registerServiceWorker()
const app = mount(App, {
  target: document.getElementById('app')!,
})
export default app
