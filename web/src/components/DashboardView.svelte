<script lang="ts">
  import { onMount } from 'svelte'
  import { Activity, ArrowRight, CircleAlert, Coins, Copy, RefreshCw, Server } from 'lucide-svelte'
  import { api, type GatewayActivity, type GatewayOverview } from '../api/client'
  import { copyToClipboard } from '../lib/clipboard'
  import { errorAdvice } from '../lib/errorAdvice'
  import { providerPath, TAB_ROUTES, type ActiveTab } from '../lib/router'
  import { isPanelVisible } from '../lib/usagePanel.svelte'
  import { formatDetailStatus, timeAgo } from './analytics/types'

  interface Props {
    navigate: (tab: ActiveTab) => void
    overview?: GatewayOverview | null
    onOverview?: (value: GatewayOverview) => void
  }
  let { navigate, overview = null, onOverview }: Props = $props()
  let inventory = $state<GatewayOverview | null>(null)
  let activity = $state<GatewayActivity | null>(null)
  let inventoryError = $state('')
  let activityError = $state('')
  let refreshing = $state(false)
  let errorWindow = $state('24h')
  let loadedWindow = $state('24h')
  let testing = $state('')
  let testResult = $state<{ id: string; text: string } | null>(null)
  let probe: AbortController | undefined

  async function testConnection(id: string, label: string) {
    if (testing || !window.confirm(`Test ${label}? This contacts the provider and may use quota. It does not test the specific model.`)) return
    testing = id
    testResult = null
    probe = new AbortController()
    try {
      const result = await api.testConnection(id, 20000, probe.signal)
      testResult = { id, text: result.valid ? 'Connection test passed' : 'Connection test failed' }
    } catch {
      testResult = { id, text: 'Test unavailable. Check the connection settings.' }
    } finally {
      testing = ''
      probe = undefined
    }
  }
  let endpoint = $state('')
  let copyStatus = $state('')
  let timer: ReturnType<typeof setTimeout> | undefined
  let controller: AbortController | null = null
  let disposed = false

  const number = new Intl.NumberFormat(undefined, { maximumFractionDigits: 0 })
  const time = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' })
  const formatCount = (value: number | null | undefined) => value == null ? 'Unavailable' : number.format(value)
  const message = (error: unknown) => error instanceof Error ? error.message : 'Request failed'
  const formatTime = (value: string) => time.format(new Date(value))
  let metrics = $derived([
    { label: 'Requests today', value: activity?.todayRequests, icon: Activity, note: 'Completed + failed · UTC daily counter' },
    { label: 'Tokens today', value: activity?.todayTokens, icon: Coins, note: 'Input + output tokens' },
    { label: 'Active providers', value: inventory?.activeProviders, icon: Server, note: 'Distinct providers with enabled connections' },
    { label: 'Failed today', value: activity?.todayFailedRequests, icon: CircleAlert, note: 'Durable UTC daily failure counter' },
  ])
  let trafficMax = $derived(Math.max(1, ...(activity?.traffic.map((bucket) => bucket.requests) ?? [])))
  let trafficTotal = $derived(activity?.traffic.reduce((total, bucket) => total + bucket.requests, 0))
  let trafficPoints = $derived(activity?.traffic.map((bucket, index) =>
    `${16 + index * 29.9},${154 - (bucket.requests / trafficMax) * 134}`
  ).join(' ') ?? '')

  function schedule() {
    clearTimeout(timer)
    if (!disposed && !document.hidden) timer = setTimeout(() => void refresh(), 30_000)
  }

  async function refresh(initialOverview: GatewayOverview | null = null) {
    if (disposed || document.hidden || refreshing) return
    clearTimeout(timer)
    refreshing = true
    controller = new AbortController()
    const signal = controller.signal
    try {
      const [summary, traffic] = await Promise.allSettled([
        initialOverview ? Promise.resolve(initialOverview) : api.getGatewayOverview(signal),
        api.getGatewayActivity(signal, errorWindow),
      ])
      if (disposed) return
      if (summary.status === 'fulfilled') {
        inventory = summary.value
        inventoryError = ''
        onOverview?.(summary.value)
      } else {
        inventory = null
        inventoryError = message(summary.reason)
      }
      if (traffic.status === 'fulfilled') {
        activity = traffic.value
        loadedWindow = errorWindow
        activityError = ''
      } else {
        activity = null
        activityError = message(traffic.reason)
      }
    } finally {
      controller = null
      if (!disposed) {
        refreshing = false
        schedule()
      }
    }
  }

  async function copyEndpoint() {
    copyStatus = await copyToClipboard(endpoint) ? 'Endpoint copied' : 'Could not copy. Select the endpoint to copy it manually.'
  }

  onMount(() => {
    endpoint = `${window.location.origin}/v1`
    inventory = overview
    void refresh(overview)
    const visibilityChanged = () => {
      if (document.hidden) clearTimeout(timer)
      else void refresh()
    }
    document.addEventListener('visibilitychange', visibilityChanged)
    return () => {
      disposed = true
      clearTimeout(timer)
      controller?.abort()
      probe?.abort()
      document.removeEventListener('visibilitychange', visibilityChanged)
    }
  })
</script>

<div class="space-y-5">
  <header class="flex flex-wrap items-start justify-between gap-3">
    <div>
      <h1 class="text-xl font-semibold text-text-main">Dashboard</h1>
      <p class="mt-1 text-sm text-text-muted">Gateway overview · today in UTC</p>
    </div>
    <button class="inline-flex items-center gap-2 rounded-[10px] border border-border bg-surface px-3 py-2 text-sm text-text-main hover:bg-surface-2 disabled:opacity-50" onclick={() => refresh()} disabled={refreshing}>
      <RefreshCw size={15} />{refreshing ? 'Refreshing…' : 'Refresh'}
    </button>
  </header>

  {#if inventoryError || activityError}
    <div class="rounded-[10px] border border-red-500/25 bg-red-500/5 p-3 text-sm text-text-main" role="alert">
      <p class="font-medium">Some dashboard data is unavailable.</p>
      {#if inventoryError}<p class="mt-1 break-words text-text-muted">Inventory: {inventoryError}</p>{/if}
      {#if activityError}<p class="mt-1 break-words text-text-muted">Traffic: {activityError}</p>{/if}
    </div>
  {/if}
  {#if activity && activity.todayRequests === null}
    <p class="rounded-[10px] border border-border bg-surface-2 p-3 text-sm text-text-muted" role="status">Today's request and failure totals are unavailable because the current UTC daily counter is missing or invalid. Recorded traffic and tokens remain available.</p>
  {/if}

  <section class="grid grid-cols-1 gap-3 min-[400px]:grid-cols-2 xl:grid-cols-4" aria-label="Gateway summary" aria-busy={refreshing}>
    {#each metrics as metric (metric.label)}
      <div class="rounded-[14px] border border-border bg-surface p-4">
        <div class="flex items-center justify-between gap-2 text-text-muted">
          <span class="text-sm">{metric.label}</span><metric.icon size={17} />
        </div>
        <p class="mt-3 text-2xl font-semibold tabular-nums text-text-main">{refreshing && metric.value === undefined ? 'Loading…' : formatCount(metric.value)}</p>
        <p class="mt-1 text-xs text-text-subtle">{metric.note}</p>
      </div>
    {/each}
  </section>

  <section class="rounded-[14px] border border-border bg-surface p-4 sm:p-5" aria-label="Traffic over the last 24 hours">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h2 class="font-semibold text-text-main">Traffic</h2>
        <p class="mt-1 text-xs text-text-muted">Last 24 hours · requests per hour</p>
      </div>
      <div class="text-right text-sm text-text-muted">
        <span class="font-medium tabular-nums text-text-main">{formatCount(trafficTotal)}</span> requests
      </div>
    </div>
    {#if activity}
      <div class="mt-4 flex items-center justify-between text-xs tabular-nums text-text-subtle">
        <span>{formatCount(trafficMax === 1 && trafficTotal === 0 ? 0 : trafficMax)} / hour peak</span>
        <span>{trafficTotal === 0 ? 'No recorded traffic' : 'Recorded traffic'}</span>
      </div>
      <svg class="mt-1 h-40 w-full text-primary sm:h-48" viewBox="0 0 720 180" preserveAspectRatio="none" role="img" aria-label={`Last 24 hours: ${formatCount(trafficTotal)} recorded requests`}>
        <title>Recorded requests in 24 hourly buckets</title>
        <path d="M16 20H704 M16 87H704 M16 154H704" fill="none" stroke="var(--app-border)" stroke-width="1" />
        <polyline points={trafficPoints} fill="none" stroke="currentColor" stroke-width="2" vector-effect="non-scaling-stroke" />
        {#each activity.traffic as bucket, index (bucket.timestamp)}
          <circle cx={16 + index * 29.9} cy={154 - (bucket.requests / trafficMax) * 134} r="2.5" fill="currentColor">
            <title>{formatTime(bucket.timestamp)}: {formatCount(bucket.requests)} requests</title>
          </circle>
        {/each}
      </svg>
      <div class="flex justify-between text-xs tabular-nums text-text-subtle">
        <span>{formatTime(activity.traffic[0].timestamp)}</span>
        <span>24 hours ago → now · local time</span>
        <span>{formatTime(activity.updatedAt)}</span>
      </div>
    {:else}
      <div class="flex h-48 items-center justify-center text-sm text-text-muted">{refreshing ? 'Loading traffic…' : 'Traffic unavailable'}</div>
    {/if}
  </section>

  <div class="grid gap-4 lg:grid-cols-2">
    <section class="min-w-0 rounded-[14px] border border-border bg-surface p-4 sm:p-5">
      <div class="flex items-center justify-between gap-3">
        <h2 class="font-semibold text-text-main">Recent errors</h2>
        <a class="inline-flex items-center gap-1 text-sm text-primary hover:underline" href="{TAB_ROUTES.analytics}?section=details">Usage <ArrowRight size={14} /></a>
      </div>
      <div class="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs text-text-muted">
        <span>5 latest groups · up to 100 failures</span>
        <select aria-label="Recent errors period" class="rounded-lg border border-border bg-surface px-2 py-1 text-text-main"
          disabled={refreshing} value={errorWindow} onchange={(event) => {
            errorWindow = event.currentTarget.value
            void refresh()
          }}>
          <option value="15m">Last 15 minutes</option>
          <option value="1h">Last hour</option>
          <option value="6h">Last 6 hours</option>
          <option value="24h">Last 24 hours</option>
        </select>
      </div>
      {#if !activity || loadedWindow !== errorWindow}
        <p class="py-8 text-center text-sm text-text-muted">{refreshing ? 'Loading errors…' : 'Error history unavailable'}</p>
      {:else if activity.recentErrors.length === 0}
        <p class="py-8 text-center text-sm text-text-muted">No recorded failures in this period.</p>
      {:else}
        <ul class="mt-3 divide-y divide-border">
          {#each activity.recentErrors as error (error.id)}
            {@const name = error.providerName || error.provider || 'Unknown provider'}
            <li class="flex items-start gap-3 py-3">
              <CircleAlert size={16} class="mt-0.5 shrink-0 text-red-500" />
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2 text-sm font-semibold">
                  {#if error.providerId}
                    <a class="inline-flex min-w-0 items-center gap-1 text-primary hover:underline" title={`${name} · ${error.providerId}`} href={providerPath(error.providerId)}>
                      <span class="truncate">{name}</span><ArrowRight size={13} class="shrink-0" />
                    </a>
                  {:else}
                    <span class="truncate text-text-main" title={name}>{name}</span>
                  {/if}
                  {#if error.count > 1}<span class="shrink-0 rounded-md bg-surface-3 px-1.5 text-xs text-text-muted" title="Failures in this group">×{error.count}</span>{/if}
                </div>
                <p class="mt-0.5 break-all text-xs text-text-muted">{error.model || 'Model not recorded'}{#if error.connectionName} · {error.connectionName}{/if}</p>
                <p class="mt-1 text-xs font-medium text-danger">{error.statusCode ? formatDetailStatus({ response: { status: error.statusCode } }) : 'Request failed'}</p>
                {#if error.recoveredAt}
                  <p class="mt-1 text-xs font-medium text-emerald-600 dark:text-emerald-400">Recovered · <time datetime={error.recoveredAt} title={new Date(error.recoveredAt).toLocaleString()}>{timeAgo(error.recoveredAt)}</time></p>
                {:else}
                  <p class="mt-1 text-xs font-medium text-text-main">{error.recoveryKnown ? 'No later success recorded' : 'Recovery unknown'}</p>
                  <p class="mt-1 text-xs leading-relaxed text-text-muted">{errorAdvice(error.statusCode)}</p>
                {/if}
                {#if error.testConnectionId}
                  {@const id = error.testConnectionId}
                  <button class="mt-2 text-xs text-primary hover:underline disabled:opacity-50" disabled={!!testing}
                    onclick={() => testConnection(id, [name, error.connectionName].filter(Boolean).join(' · '))}>
                    {testing === id ? 'Testing…' : 'Test connection'}
                  </button>
                  {#if testResult?.id === id}<p role="status" class="mt-1 text-xs text-text-muted">{testResult.text}</p>{/if}
                {/if}
              </div>
              <div class="flex shrink-0 flex-col items-end gap-2 text-xs">
                <time class="tabular-nums text-text-subtle" datetime={error.timestamp} title={new Date(error.timestamp).toLocaleString()}>{timeAgo(error.timestamp)}</time>
                {#if isPanelVisible('details.requests') && isPanelVisible('details.payload')}
                  <a class="text-primary hover:underline" aria-label={`View latest log for ${name}`} href={`${TAB_ROUTES.analytics}?section=details&requestId=${encodeURIComponent(error.id)}`}>View log</a>
                {/if}
              </div>
            </li>
          {/each}
        </ul>
      {/if}
      <p class="mt-2 text-xs leading-relaxed text-text-subtle">Grouped by provider, connection, model and HTTP status. Recovery means the latest recorded request for the same provider, connection and model succeeded after the failure. Manual tests are separate.</p>
    </section>

    <section class="min-w-0 rounded-[14px] border border-border bg-surface p-4 sm:p-5">
      <h2 class="font-semibold text-text-main">Gateway endpoint</h2>
      <p class="mt-1 text-xs text-text-muted">OpenAI-compatible base URL · no access key included</p>
      <div class="mt-4 flex flex-wrap items-center gap-2 rounded-[10px] border border-border bg-surface-2 p-3">
        <code class="min-w-0 flex-1 select-all break-all text-sm text-text-main">{endpoint || 'Loading endpoint…'}</code>
        <button class="inline-flex items-center gap-1.5 rounded-lg border border-border bg-surface px-2.5 py-1.5 text-xs text-text-main hover:bg-surface-3" onclick={copyEndpoint} disabled={!endpoint}><Copy size={14} />Copy</button>
      </div>
      <p class="mt-2 min-h-4 text-xs text-text-muted" role="status">{copyStatus}</p>
      <div class="mt-4 space-y-3 border-t border-border pt-4 text-sm">
        <h3 class="font-semibold text-text-main">Connection health</h3>
        <p class="text-xs text-text-muted">Saved connection status · no automatic tests</p>
        <div class="flex justify-between gap-3 text-text-muted"><span>Enabled connections</span><span class="tabular-nums text-text-main">{inventory ? `${number.format(inventory.activeConnections)} / ${number.format(inventory.totalConnections)}` : 'Unavailable'}</span></div>
        <div class="flex justify-between gap-3 text-text-muted"><span>Enabled without recorded errors</span><span class="tabular-nums text-text-main">{formatCount(inventory ? inventory.activeConnections - inventory.failingConnections : null)}</span></div>
        <div class="flex justify-between gap-3 text-text-muted"><span>Disabled</span><span class="tabular-nums text-text-main">{formatCount(inventory ? inventory.totalConnections - inventory.activeConnections : null)}</span></div>
        <div class="flex justify-between gap-3 text-text-muted"><span>Enabled with recorded errors</span><span class="tabular-nums text-text-main">{formatCount(inventory?.failingConnections)}</span></div>
        <div class="flex flex-wrap gap-x-4 gap-y-2 pt-1">
          <button class="text-primary hover:underline" onclick={() => navigate('connections')}>Manage providers</button>
          <button class="text-primary hover:underline" onclick={() => navigate('keys')}>Manage access keys</button>
        </div>
      </div>
    </section>
  </div>
  <p class="text-xs text-text-subtle">Refreshes every 30 seconds while this page is visible.{#if activity} Updated {formatTime(activity.updatedAt)}.{/if}</p>
</div>
