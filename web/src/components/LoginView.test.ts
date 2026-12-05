// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// Login presentation guards. The login view has no testable module of its own:
// the acceptance is about markup (no Telegram link anywhere, docs/github
// anchors keeping their new class, the mobile caption staying mobile-only),
// so the guard reads the component source directly.
// This is the same "source is the contract" pattern the sitegen tests use.
import { describe, expect, it } from 'bun:test'
import { readFileSync } from 'node:fs'

const source = readFileSync(new URL('./LoginView.svelte', import.meta.url), 'utf8')

describe('LoginView presentation contract', () => {
  it('ships no Telegram link or button', () => {
    // Markup only: line 1 is the provenance header comment (t.me/aiclub_id),
    // a canary that must stay untouched — it is not a UI link.
    const markup = source.slice(source.indexOf('</script>') + '</script>'.length)
    expect(markup).not.toContain('t.me')
    expect(markup).not.toContain('Telegram')
    expect(source).not.toContain("t('Telegram")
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

  it('has no Telegram keys left in the id and zh dictionaries', () => {
    const id = readFileSync(new URL('../locales/id.json', import.meta.url), 'utf8')
    const zh = readFileSync(new URL('../locales/zh.json', import.meta.url), 'utf8')
    expect(id).not.toContain('"Telegram')
    expect(zh).not.toContain('"Telegram')
  })

  it('keeps the login page bright regardless of dashboard theme', () => {
    expect(source).toContain('login-theme')
    expect(source).toContain('--9x-accent: #e56a4a')
  })
})
