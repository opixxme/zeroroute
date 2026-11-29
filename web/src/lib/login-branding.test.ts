import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'bun:test'

const WEB_ROOT = join(import.meta.dirname, '..', '..')
const read = (path: string) => readFileSync(join(WEB_ROOT, path), 'utf8')

describe('ZRouterX login branding', () => {
  it('uses current product copy without legacy login slogans', () => {
    const login = read('src/components/LoginView.svelte')
    const markup = login.slice(login.indexOf('</script>') + '</script>'.length)
    expect(markup).toContain("t('Native Go Gateway')")
    expect(markup).toContain('&rarr;zx:')
    expect(markup).not.toMatch(/9R Next Go Generation|&rarr;9x:/)
  })

  it('uses the current slogan in the dashboard footer and Chinese locale', () => {
    expect(read('src/App.svelte')).toContain("t('ZRouterX — Native Go Gateway')")
    const zh = JSON.parse(read('src/locales/zh.json')) as Record<string, string>
    expect(zh['Native Go Gateway']).toBe('原生 Go 网关')
    expect(zh['ZRouterX — Native Go Gateway']).toBe('ZRouterX — 原生 Go 网关')
    expect(zh['9R Next Go Generation']).toBeUndefined()
  })

  it('keeps an editable, self-hosted ZRouterX logo source', () => {
    const logo = read('public/logo-zrouterx.svg')
    expect(logo).toContain('<title>ZRouterX</title>')
    expect(logo).toContain('viewBox="0 0 128 128"')
    expect(logo).not.toMatch(/<(?:image|script|foreignObject)\b|(?:href|src)=/i)
  })
})
