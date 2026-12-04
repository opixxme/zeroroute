// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// Login presentation guards. The login view has no testable module of its own:
// the acceptance is about markup (a Telegram link present in every panel
// state, docs/github anchors keeping their new class, the mobile caption
// staying mobile-only), so the guard reads the component source directly.
// This is the same "source is the contract" pattern the sitegen tests use.
import { describe, expect, it } from 'bun:test'
import { readFileSync } from 'node:fs'

const source = readFileSync(new URL('./LoginView.svelte', import.meta.url), 'utf8')

describe('LoginView presentation contract', () => {
  it('ships the Telegram link to aiclub_id', () => {
    expect(source).toContain('href="https://t.me/aiclub_id"')
    expect(source).toContain('noopener noreferrer')
  })

  it('keeps docs and github anchors with the uiverse class', () => {
    expect(source).toMatch(/href=\{DOCS_URL\}[^>]*class="[^"]*gl-uiverse/)
    expect(source).toMatch(/href=\{GITHUB_URL\}[^>]*class="[^"]*gl-uiverse/)
  })

  it('keeps the mobile caption mobile-only', () => {
    expect(source).toMatch(/<p class="md:hidden[^"]*">/)
  })

  it('attributions the uiverse MIT source', () => {
    expect(source).toContain('elijahgummer')
    expect(source).toContain('bright-chicken-11')
  })

  it('gates hover effects for touch devices', () => {
    expect(source).toContain('@media (hover: hover)')
    expect(source).toContain('prefers-reduced-motion: reduce')
  })

  it('has i18n keys in both id and zh dictionaries', () => {
    const id = readFileSync(new URL('../locales/id.json', import.meta.url), 'utf8')
    const zh = readFileSync(new URL('../locales/zh.json', import.meta.url), 'utf8')
    expect(id).toContain('"Telegram — AICLUB"')
    expect(zh).toContain('"Telegram — AICLUB"')
  })
})
