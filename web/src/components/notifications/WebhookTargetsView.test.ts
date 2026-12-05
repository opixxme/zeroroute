// 9RouterX — port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// Webhook targets guard: the 'telegram' entry in TARGET_TYPES is a
// functional notification channel, not a Telegram button or link — the
// dashboard Telegram purge deliberately leaves it alone.
import { describe, expect, it } from 'bun:test'
import { readFileSync } from 'node:fs'

const source = readFileSync(new URL('./WebhookTargetsView.svelte', import.meta.url), 'utf8')

describe('WebhookTargetsView channels', () => {
  it("keeps 'telegram' as a notification channel", () => {
    expect(source).toContain("const TARGET_TYPES = ['telegram', 'discord', 'slack', 'generic']")
  })
})
