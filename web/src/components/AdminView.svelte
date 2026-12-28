<!-- 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { onMount } from 'svelte'
  import Card from '../lib/ui/Card.svelte'
  import Button from '../lib/ui/Button.svelte'
  import Badge from '../lib/ui/Badge.svelte'
  import Input from '../lib/ui/Input.svelte'
  import {
    api,
    getAuthHeaders,
    responseErrorMessage,
    type BlockedIP,
    type DatabaseStats,
    type IPRanking,
    type LoginLockout,
    type VaultStatus,
  } from '../api/client'
  import type { ActiveTab } from '../lib/router'
  import { notifications } from '../lib/notifications'

  interface Props {
    onNavigate?: (tab: ActiveTab) => void
  }

  let { onNavigate = () => {} }: Props = $props()

  let loading = $state(true)
  let loadError = $state('')

  let vault = $state<VaultStatus | null>(null)
  let ranking = $state<IPRanking[]>([])
  let blocklist = $state<BlockedIP[]>([])
  let lockouts = $state<LoginLockout[]>([])
  let dbStats = $state<DatabaseStats | null>(null)
  let doctorStatus = $state('')
  let doctorChecks = $state<{ name: string; status: string; detail?: string; fixHint?: string }[]>([])
  let version = $state('')

  // Spam & abuse form
  let blockIp = $state('')
  let blockReason = $state('')
  let blocking = $state(false)

  // Maintenance
  let breakerProvider = $state('')
  let breakerModel = $state('')
  let backupPassword = $state('')
  let maintenanceBusy = $state<string | null>(null)
  let maintenanceNote = $state('')

  async function load() {
    loading = true
    loadError = ''
    try {
      const [v, r, b, l, d, doc, ver] = await Promise.all([
        api.getVaultStatus(),
        api.getIPRanking(),
        api.getIPBlocklist(),
        api.getLoginLockouts(),
        api.getDatabaseStats(),
        api.getDoctor(),
        api.getSystemVersion(),
      ])
      vault = v
      ranking = r
      blocklist = b
      lockouts = l
      dbStats = d
      doctorStatus = doc.status
      doctorChecks = doc.checks
      version = ver.currentVersion
    } catch (e) {
      loadError = e instanceof Error ? e.message : 'Failed to load admin data.'
    } finally {
      loading = false
    }
  }

  onMount(load)

  async function reloadSpam() {
    try {
      ranking = await api.getIPRanking()
      blocklist = await api.getIPBlocklist()
    } catch (e) {
      notifications.error(e instanceof Error ? e.message : 'Failed to reload spam data.')
    }
  }

  async function blockIpSubmit() {
    const ip = blockIp.trim()
    if (!ip) return
    blocking = true
    try {
      await api.blockIP(ip, blockReason.trim())
      notifications.success(`Blocked ${ip}.`)
      blockIp = ''
      blockReason = ''
      await reloadSpam()
    } catch (e) {
      notifications.error(e instanceof Error ? e.message : 'Failed to block IP.')
    } finally {
      blocking = false
    }
  }

  async function unblockIp(ip: string) {
    try {
      await api.unblockIP(ip)
      notifications.success(`Unblocked ${ip}.`)
      await reloadSpam()
    } catch (e) {
      notifications.error(e instanceof Error ? e.message : 'Failed to unblock IP.')
    }
  }

  async function unlockIp(ip: string) {
    try {
      await api.unlockLoginIP(ip)
      notifications.success(`Login lock lifted for ${ip}.`)
      lockouts = await api.getLoginLockouts()
    } catch (e) {
      notifications.error(e instanceof Error ? e.message : 'Failed to unlock IP.')
    }
  }

  async function revokeAllSessions() {
    if (
      !confirm(
        'Revoke every dashboard session, including your own? You will be logged out and must log in again.'
      )
    ) {
      return
    }
    try {
      await api.revokeSessions()
      notifications.success('All dashboard sessions revoked. Log in again.')
    } catch (e) {
      notifications.error(e instanceof Error ? e.message : 'Failed to revoke sessions.')
    }
  }

  async function runMaintenance(kind: string, fn: () => Promise<string>) {
    maintenanceBusy = kind
    maintenanceNote = ''
    try {
      maintenanceNote = await fn()
    } catch (e) {
      notifications.error(e instanceof Error ? e.message : 'Maintenance action failed.')
    } finally {
      maintenanceBusy = null
    }
  }

  function formatBytes(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
    return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
  }

  function formatTime(iso: string): string {
    if (!iso) return '—'
    const d = new Date(iso)
    if (Number.isNaN(d.getTime())) return iso
    return d.toLocaleString()
  }
</script>

<div class="space-y-5">
  <p class="text-sm text-text-muted">
    One place for gateway administration: security, spam &amp; abuse, API keys, system status, and
    maintenance. Actions here change live state — blocking an IP refuses its traffic immediately.
  </p>

  {#if loading}
    <div class="flex min-h-[40vh] items-center justify-center text-text-muted">Loading admin data…</div>
  {:else if loadError}
    <Card title="Failed to load">
      <p class="text-sm text-text-muted">{loadError}</p>
      <div class="mt-3">
        <Button onclick={load}>Retry</Button>
      </div>
    </Card>
  {:else}
    <!-- Security center -->
    <Card title="Security center" subtitle="Encryption, login lockouts, and sessions">
      <div class="space-y-4">
        <div class="flex flex-wrap items-center gap-3 text-sm">
          <span class="material-symbols-outlined text-[20px] text-brand-500" aria-hidden="true">shield_lock</span>
          {#if vault}
            {#if vault.enabled}
              <span class="text-text-main">
                Credential encryption is <strong>on</strong>: {vault.sealedCount} sealed, {vault.plaintextCount}
                plaintext.
              </span>
            {:else}
              <span class="text-text-main">
                Credential encryption is <strong>off</strong> (no master key set): {vault.sealedCount} sealed,
                {vault.plaintextCount} plaintext.
              </span>
            {/if}
            <span class="text-xs text-text-subtle">
              Rows with no credentials at all count as plaintext, so that number alone does not prove keys are
              exposed.
            </span>
          {:else}
            <span class="text-text-muted">Vault status unavailable.</span>
          {/if}
          <button type="button" class="text-sm text-brand-500 hover:underline" onclick={() => onNavigate('security')}>
            Manage 2FA &amp; vault on the Security page →
          </button>
        </div>

        <div>
          <h3 class="mb-2 text-sm font-semibold text-text-main">Login lockouts</h3>
          {#if lockouts.length === 0}
            <p class="text-sm text-text-muted">No login failures in the current window — nobody is locked out.</p>
          {:else}
            <ul class="divide-y divide-border-subtle">
              {#each lockouts as row (row.ip)}
                <li class="flex flex-wrap items-center justify-between gap-2 py-2">
                  <div class="text-sm">
                    <span class="font-mono font-medium text-text-main">{row.ip}</span>
                    <span class="ml-2 text-text-muted">{row.fails} fails</span>
                    {#if row.locked}
                      <Badge>Locked until {formatTime(row.lockUntil)}</Badge>
                    {:else}
                      <Badge>Not locked</Badge>
                    {/if}
                  </div>
                  {#if row.locked}
                    <Button variant="secondary" onclick={() => unlockIp(row.ip)}>Unlock</Button>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}
        </div>

        <div class="flex flex-wrap items-center gap-3 border-t border-border-subtle pt-4">
          <div class="text-sm">
            <div class="font-medium text-text-main">Revoke all dashboard sessions</div>
            <div class="text-xs text-text-muted">
              Invalidates every login, including your own — log in again right after. A stolen session stops
              working immediately.
            </div>
          </div>
          <Button variant="secondary" onclick={revokeAllSessions}>Revoke all sessions</Button>
        </div>
      </div>
    </Card>

    <!-- Spam & abuse -->
    <Card title="Spam & abuse" subtitle="Top callers since the gateway process started — a restart resets the ranking">
      <div class="space-y-4">
        {#if ranking.length === 0}
          <p class="text-sm text-text-muted">No engine requests since the gateway started — nothing to rank yet.</p>
        {:else}
          <div class="overflow-x-auto">
            <table class="w-full min-w-[560px] text-sm">
              <thead>
                <tr class="text-left text-xs text-text-muted">
                  <th class="pb-2 pr-3 font-medium">IP</th>
                  <th class="pb-2 pr-3 font-medium">Requests</th>
                  <th class="pb-2 pr-3 font-medium">Errors</th>
                  <th class="pb-2 pr-3 font-medium">429s</th>
                  <th class="pb-2 pr-3 font-medium">Keys</th>
                  <th class="pb-2 pr-3 font-medium">Last seen</th>
                  <th class="pb-2 font-medium"></th>
                </tr>
              </thead>
              <tbody>
                {#each ranking as row (row.ip)}
                  <tr class="border-t border-border-subtle">
                    <td class="py-2 pr-3 font-mono text-text-main">
                      {row.ip}
                      {#if row.blocked}
                        <Badge>Blocked</Badge>
                      {/if}
                    </td>
                    <td class="py-2 pr-3 text-text-main">{row.requests.toLocaleString()}</td>
                    <td class="py-2 pr-3 text-text-main">{row.errors.toLocaleString()}</td>
                    <td class="py-2 pr-3 text-text-main">{row.rateLimited.toLocaleString()}</td>
                    <td class="py-2 pr-3 font-mono text-xs text-text-muted">{row.keys.join(', ') || '—'}</td>
                    <td class="py-2 pr-3 text-text-muted">{formatTime(row.lastSeen)}</td>
                    <td class="py-2 text-right">
                      {#if row.blocked}
                        <Button variant="secondary" onclick={() => unblockIp(row.ip)}>Unblock</Button>
                      {:else}
                        <Button
                          variant="secondary"
                          onclick={() => {
                            blockIp = row.ip
                            blockReason = ''
                            blockIpSubmit()
                          }}>Block</Button
                        >
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
        <p class="text-xs text-text-subtle">
          No country flags: the gateway ships no GeoIP database, and a guessed country would be a fabrication.
          A blocked IP gets 403 on every public LLM endpoint before any provider call; the dashboard login is
          never blocked, so you can always get back in and unblock.
        </p>

        <div class="flex flex-wrap items-end gap-2 border-t border-border-subtle pt-4">
          <div class="w-44">
            <Input label="Block an IP" placeholder="203.0.113.7" bind:value={blockIp} />
          </div>
          <div class="min-w-44 flex-1">
            <Input label="Reason (optional)" placeholder="spam" bind:value={blockReason} />
          </div>
          <Button onclick={blockIpSubmit} disabled={blocking || !blockIp.trim()}>Block IP</Button>
        </div>

        {#if blocklist.length > 0}
          <div>
            <h3 class="mb-2 text-sm font-semibold text-text-main">Blocked IPs ({blocklist.length})</h3>
            <ul class="divide-y divide-border-subtle">
              {#each blocklist as row (row.ip)}
                <li class="flex flex-wrap items-center justify-between gap-2 py-2 text-sm">
                  <div>
                    <span class="font-mono font-medium text-text-main">{row.ip}</span>
                    {#if row.reason}
                      <span class="ml-2 text-text-muted">{row.reason}</span>
                    {/if}
                    <span class="ml-2 text-xs text-text-subtle">since {formatTime(row.createdAt)}</span>
                  </div>
                  <Button variant="secondary" onclick={() => unblockIp(row.ip)}>Unblock</Button>
                </li>
              {/each}
            </ul>
          </div>
        {/if}
      </div>
    </Card>

    <Button variant="secondary" onclick={() => onNavigate('keys')}>Key Management</Button>

    <!-- System status -->
    <Card title="System status" subtitle="Gateway health checks and version">
      <div class="mb-3 flex flex-wrap items-center gap-3 text-sm">
        <span class="text-text-muted">Version</span>
        <span class="font-medium text-text-main">{version || '—'}</span>
        {#if doctorStatus}
          <Badge>{doctorStatus}</Badge>
        {/if}
        <button type="button" class="text-sm text-brand-500 hover:underline" onclick={() => onNavigate('monitoring')}>
          Server specs on the Monitoring page →
        </button>
      </div>
      {#if doctorChecks.length === 0}
        <p class="text-sm text-text-muted">No health checks reported.</p>
      {:else}
        <ul class="divide-y divide-border-subtle">
          {#each doctorChecks as check (check.name)}
            <li class="flex flex-wrap items-start justify-between gap-2 py-2 text-sm">
              <div>
                <span class="font-medium text-text-main">{check.name}</span>
                {#if check.detail}
                  <span class="ml-2 text-text-muted">{check.detail}</span>
                {/if}
                {#if check.fixHint}
                  <div class="text-xs text-text-subtle">{check.fixHint}</div>
                {/if}
              </div>
              <Badge>{check.status}</Badge>
            </li>
          {/each}
        </ul>
      {/if}
    </Card>

    <!-- Maintenance -->
    <Card title="Maintenance" subtitle="Database, breakers, backup, and restart">
      <div class="space-y-4 text-sm">
        {#if dbStats}
          <div class="flex flex-wrap gap-x-6 gap-y-1 text-text-muted">
            <span>Database <strong class="text-text-main">{formatBytes(dbStats.databaseSizeBytes)}</strong></span>
            <span
              >Reclaimable <strong class="text-text-main">{formatBytes(dbStats.reclaimableBytes)}</strong></span
            >
            <span
              >Request details
              <strong class="text-text-main">{dbStats.requestDetailsCount.toLocaleString()}</strong></span
            >
            <span
              >Usage rows
              <strong class="text-text-main">{dbStats.usageHistoryCount.toLocaleString()}</strong></span
            >
          </div>
        {/if}
        <div class="flex flex-wrap gap-2">
          <Button
            variant="secondary"
            disabled={maintenanceBusy !== null}
            onclick={() =>
              runMaintenance('vacuum', async () => {
                const res = await api.vacuumDatabase()
                dbStats = await api.getDatabaseStats()
                return `VACUUM done — database now ${formatBytes(res.databaseSizeBytes)}.`
              })}>VACUUM database</Button
          >
          <Button
            variant="secondary"
            disabled={maintenanceBusy !== null}
            onclick={() =>
              runMaintenance('prune', async () => {
                const res = await api.pruneDatabase()
                dbStats = await api.getDatabaseStats()
                return `Pruned ${res.pruned.toLocaleString()} old request-detail rows.`
              })}>Prune old request details</Button
          >
          <Button
            variant="secondary"
            disabled={maintenanceBusy !== null}
            onclick={() =>
              runMaintenance('free-health', async () => {
                const res = await api.resetFreeProvidersHealth()
                return `Cleared cooldowns for ${res.clearedNow} free providers.`
              })}>Reset free-provider health</Button
          >
        </div>
        <div class="flex flex-wrap items-end gap-2 border-t border-border-subtle pt-4">
          <div class="w-44">
            <Input label="Provider (breaker reset)" placeholder="gonka" bind:value={breakerProvider} />
          </div>
          <div class="w-64">
            <Input label="Model (optional)" placeholder="deepseek-ai/DeepSeek-V4" bind:value={breakerModel} />
          </div>
          <Button
            variant="secondary"
            disabled={maintenanceBusy !== null || !breakerProvider.trim()}
            onclick={() =>
              runMaintenance('breaker', async () => {
                await api.resetHealth(breakerProvider.trim(), breakerModel.trim() || undefined)
                return `Health reset for ${breakerProvider.trim()}${breakerModel.trim() ? ` / ${breakerModel.trim()}` : ''}.`
              })}>Reset breaker</Button
          >
        </div>
        <div class="flex flex-wrap items-end gap-2 border-t border-border-subtle pt-4">
          <div class="w-64">
            <Input
              label="Dashboard password (backup download)"
              type="password"
              placeholder="Required to export the database"
              bind:value={backupPassword}
            />
          </div>
          <Button
            variant="secondary"
            disabled={maintenanceBusy !== null || !backupPassword}
            onclick={() =>
              runMaintenance('backup', async () => {
                const res = await fetch('/api/settings/database', {
                  headers: { ...getAuthHeaders(), 'x-9r-password': backupPassword },
                })
                if (!res.ok) {
                  throw new Error(await responseErrorMessage(res, 'Failed to export database'))
                }
                const blob = await res.blob()
                const url = URL.createObjectURL(blob)
                const a = document.createElement('a')
                const stamp = new Date().toISOString().replace(/[.:]/g, '-')
                a.href = url
                a.download = `zeroroute-backup-${stamp}.json`
                document.body.appendChild(a)
                a.click()
                setTimeout(() => {
                  document.body.removeChild(a)
                  URL.revokeObjectURL(url)
                }, 1000)
                backupPassword = ''
                return 'Backup download started.'
              })}>Download backup</Button
          >
          <Button
            variant="secondary"
            disabled={maintenanceBusy !== null}
            onclick={() => {
              if (
                !confirm(
                  'Restart the gateway process? In Docker with a restart policy it comes back on its own; otherwise start it manually.'
                )
              ) {
                return
              }
              runMaintenance('restart', async () => {
                await api.shutdownServer()
                return 'Shutdown requested — the gateway is stopping.'
              })
            }}>Restart gateway</Button
          >
        </div>
        <p class="text-xs text-text-subtle">
          There is no "clear cache" button: the gateway has no cache-clear endpoint, so nothing here pretends to
          clear one. Pruning old request details is the disk cleanup.
        </p>
        {#if maintenanceNote}
          <p class="text-sm text-text-main">{maintenanceNote}</p>
        {/if}
      </div>
    </Card>
  {/if}
</div>
