// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// TopBar presentation guards: the Telegram group card was removed from the
// resources menu, so the guard reads the component source directly — the
// same "source is the contract" pattern the LoginView tests use.
import { describe, expect, it } from 'bun:test'
import { readFileSync } from 'node:fs'

const source = readFileSync(new URL('./TopBar.svelte', import.meta.url), 'utf8')

describe('TopBar presentation contract', () => {
  it('ships no Telegram link or button', () => {
    // Markup only: line 1 is the provenance header comment (t.me/aiclub_id),
    // a canary that must stay untouched — it is not a UI link.
    const markup = source.slice(source.indexOf('</script>') + '</script>'.length)
    expect(markup).not.toContain('t.me')
    expect(markup).not.toContain('Telegram')
    expect(source).not.toContain('TELEGRAM_GROUP_URL')
    expect(source).not.toContain("t('Telegram Group')")
  })

  it('keeps the GitHub and Releases cards', () => {
    expect(source).toContain('github.com/opixxme/zeroroute/releases')
    expect(source).toContain("t('GitHub Repository')")
  })
})
