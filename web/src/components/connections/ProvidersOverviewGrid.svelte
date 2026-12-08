<!-- 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { t } from '../../lib/i18n.svelte'
  import { onDestroy } from 'svelte'
  import { notifications } from '../../lib/notifications'
  import { Download, Play, Plus, Search, Server } from 'lucide-svelte'
  import { api, type ConnectionSummary, type ProviderNode } from '../../api/client'
  import Button from '../../lib/ui/Button.svelte'
  import { PROVIDER_CATALOG, isChatProvider } from '../../lib/providers'
  import ProviderCard from './ProviderCard.svelte'
  import { matchesFilter, matchesSearch, providerAuthTypes, type ProviderStatusFilter } from './types'
  import { createProviderSummaryLookup } from './providerStats'
  import { SWEEP_TIMEOUT_MS, runBoundedSweep } from './boundedSweep'
  import Pagination from '../Pagination.svelte'
  import { providerPage } from './providerPage'
  interface Props {
    connectionSummary: ConnectionSummary
    providerNodes: ProviderNode[]
    onSelectProvider: (id: string) => void
    onToggleAll: (id: string, active: boolean) => void
    /** Opens the unified add-custom-provider dialog; the modal owns the type. */
    onAddCustom: () => void
    /** Opens the import surface. Optional so existing callers keep working. */
    onImport?: () => void
    /** Refresh the connection list after a sweep (server testStatus write-back). */
    onRefresh?: () => void
    /**
     * Status filter, lifted to the app shell so the health cards on the
     * landing page can open this tab pre-filtered. Defaults to 'all'.
     */
    statusFilter?: ProviderStatusFilter
  }

  let {
    connectionSummary,
    providerNodes = [],
    onSelectProvider,
    onToggleAll,
    onAddCustom,
    onImport,
    onRefresh = () => {},
    statusFilter = $bindable<ProviderStatusFilter>('all'),
  }: Props = $props()

  let searchQuery = $state('')
  let pages = $state({ custom: 1, oauth: 1, free: 1, apikey: 1, web: 1 })

  $effect(() => {
    // Search/status apply to the complete catalog, then start each result at page one.
    void searchQuery
    void statusFilter
    pages = { custom: 1, oauth: 1, free: 1, apikey: 1, web: 1 }
  })

  let getStats = $derived(createProviderSummaryLookup(connectionSummary.groups))

  // Single-select status chips (same pill style as ModelFilterChips): the
  // dropdown this replaced hid the options behind a click, and the new
  // "No API key" filter deserves to be seen, not discovered. Alive/Dead
  // are the operator-facing names for the connected/error rollups.
  const STATUS_CHIPS: { value: ProviderStatusFilter; label: string; title: string }[] = [
    { value: 'all', label: 'All', title: 'Show all providers' },
    { value: 'connected', label: 'Alive', title: 'Providers with at least one alive connection' },
    { value: 'error', label: 'Dead', title: 'Providers with at least one failed connection' },
    { value: 'no_key', label: 'No API Key', title: 'Providers with an API-key connection that has no key on file' },
    { value: 'disabled', label: 'Disabled', title: 'Providers switched off' },
    { value: 'not_connected', label: 'Not Connected', title: 'Providers with no connections yet' },
  ]

  function statusChipClass(on: boolean): string {
    return on
      ? 'inline-flex items-center gap-1 rounded-full border border-brand-500/40 bg-brand-500/10 px-2 py-0.5 text-[11px] font-medium text-brand-500 cursor-pointer transition-colors hover:bg-brand-500/20'
      : 'inline-flex items-center gap-1 rounded-full border border-border bg-surface-2 px-2 py-0.5 text-[11px] font-medium text-text-muted cursor-pointer transition-colors hover:text-text-main hover:border-text-muted/40'
  }

  // 1. Custom Providers
  let customNodes = $derived(
    providerNodes
      .filter((n) => matchesSearch(n.name, searchQuery, n.id) && matchesFilter(getStats(n.id), statusFilter))
      .map((n) => ({ ...n, stats: getStats(n.id) }))
  )

  // 2. OAuth Providers
  let oauthProviders = $derived(
    PROVIDER_CATALOG
      .filter((p) => isChatProvider(p) && !p.hidden && p.category === 'oauth' && matchesSearch(p.name, searchQuery, p.id, p.alias) && matchesFilter(getStats(p.id, providerAuthTypes(p, ['oauth'])), statusFilter))
      .map((p) => ({ ...p, stats: getStats(p.id, providerAuthTypes(p, ['oauth'])) }))
      .sort((a, b) => (b.stats.connected > 0 ? 1 : 0) - (a.stats.connected > 0 ? 1 : 0) || a.name.localeCompare(b.name))
  )

  // 3. Free Tier Providers
  let freeTierProviders = $derived(
    PROVIDER_CATALOG
      .filter((p) => isChatProvider(p) && !p.hidden && (p.category === 'free' || p.category === 'freeTier') && matchesSearch(p.name, searchQuery, p.id, p.alias) && matchesFilter(getStats(p.id), statusFilter, p.noAuth))
      .map((p) => ({ ...p, stats: getStats(p.id) }))
      .sort((a, b) => (b.stats.connected > 0 || b.noAuth ? 1 : 0) - (a.stats.connected > 0 || a.noAuth ? 1 : 0) || a.name.localeCompare(b.name))
  )

  // 4. API Key Providers
  let apikeyProviders = $derived(
    PROVIDER_CATALOG
      .filter((p) => isChatProvider(p) && !p.hidden && (p.category === 'apikey') && matchesSearch(p.name, searchQuery, p.id, p.alias) && matchesFilter(getStats(p.id, providerAuthTypes(p, ['apikey', 'api_key'])), statusFilter))
      .map((p) => ({ ...p, stats: getStats(p.id, providerAuthTypes(p, ['apikey', 'api_key'])) }))
      .sort((a, b) => (b.stats.connected > 0 ? 1 : 0) - (a.stats.connected > 0 ? 1 : 0) || a.name.localeCompare(b.name))
  )

  // 5. Web Cookie Providers — the lane providers that authenticate with a
  // browser session cookie. Always rendered so the operator sees the category
  // exists; opt-in lanes carry the disabled flag from the catalog.
  let webCookieProviders = $derived(
    PROVIDER_CATALOG.filter((p) => isChatProvider(p) && !p.hidden && p.category === 'webCookie' && matchesSearch(p.name, searchQuery, p.id, p.alias) && matchesFilter(getStats(p.id), statusFilter))
      .map((p) => ({ ...p, stats: getStats(p.id) }))
      .sort((a, b) => a.name.localeCompare(b.name))
  )

  let customPage = $derived(providerPage(customNodes, pages.custom))
  let oauthPage = $derived(providerPage(oauthProviders, pages.oauth))
  let freePage = $derived(providerPage(freeTierProviders, pages.free))
  let apikeyPage = $derived(providerPage(apikeyProviders, pages.apikey))
  let webPage = $derived(providerPage(webCookieProviders, pages.web))

  $effect(() => {
    // A refresh/deletion can shrink a category while the operator is on its last page.
    pages.custom = customPage.page
    pages.oauth = oauthPage.page
    pages.free = freePage.page
    pages.apikey = apikeyPage.page
    pages.web = webPage.page
  })

  // "Test All" sweeps: every tier gets a real probe sweep through the
  // shared bounded pool (boundedSweep.ts): six probes at a time, so one
  // slow probe — the backend allows up to 15s per probe — stalls only its
  // own worker instead of freezing the whole queue the way a sequential
  // sweep did. The tier buttons used to be stubs that only showed a
  // "Testing..." notification and never tested anything; that is exactly
  // what read as "just loading".
  //
  // "All" means all connections of the tier, not just the filtered rows —
  // the button says Test All, and the search/status chips only narrow the
  // view. The per-tier connection lists below deliberately ignore the
  // search/status filters, mirroring how customConnections already did.
  type TierKey = 'custom' | 'oauth' | 'free' | 'apikey'

  interface TierSweepState {
    isTesting: boolean
    isStopping: boolean
    stop: boolean
    abort: AbortController | null
    summary: {
      total: number
      completed: number
      passed: number
      failed: number
      stopped: boolean
    } | null
  }

  function freshTierSweepState(): TierSweepState {
    return { isTesting: false, isStopping: false, stop: false, abort: null, summary: null }
  }

  let tierSweeps = $state<Record<TierKey, TierSweepState>>({
    custom: freshTierSweepState(),
    oauth: freshTierSweepState(),
    free: freshTierSweepState(),
    apikey: freshTierSweepState(),
  })

  onDestroy(() => {
    for (const state of Object.values(tierSweeps)) {
      state.stop = true
      state.abort?.abort()
    }
  })

  const TIER_LABELS: Record<TierKey, string> = {
    custom: 'Custom providers',
    oauth: 'OAuth providers',
    free: 'Free Tier providers',
    apikey: 'API Key providers',
  }

  function tierProviders(tier: TierKey): Map<string, string[] | null> {
    if (tier === 'custom') return new Map(providerNodes.map((n) => [n.id, null]))
    const types = tier === 'oauth' ? ['oauth'] : tier === 'apikey' ? ['apikey', 'api_key'] : []
    return new Map(PROVIDER_CATALOG
      .filter((p) => isChatProvider(p) && !p.hidden && (tier === 'free' ? p.category === 'free' || p.category === 'freeTier' : p.category === tier))
      .map((p) => [p.id, tier === 'free' ? null : providerAuthTypes(p, types)]))
  }

  function tierCount(tier: TierKey): number {
    const providers = tierProviders(tier)
    return connectionSummary.groups.reduce((total, group) => {
      if (!providers.has(group.provider)) return total
      const types = providers.get(group.provider)
      return total + (!types?.length || types.includes(group.authType) ? group.total : 0)
    }, 0)
  }

  let customConnections = $derived(tierCount('custom'))
  let oauthConnections = $derived(tierCount('oauth'))
  let freeTierConnections = $derived(tierCount('free'))
  let apikeyConnections = $derived(tierCount('apikey'))

  async function runTierTestAll(tier: TierKey) {
    const state = tierSweeps[tier]
    if (state.isTesting || tierCount(tier) === 0) return
    state.isTesting = true
    state.isStopping = false
    state.stop = false
    state.abort = new AbortController()
    const signal = state.abort.signal
    state.summary = { total: tierCount(tier), completed: 0, passed: 0, failed: 0, stopped: false }
    try {
      // An explicit sweep needs all matching accounts, not just visible cards.
      const providers = tierProviders(tier)
      const inventory = await api.getConnections(undefined, signal)
      const items = inventory.filter((conn) => {
        if (!providers.has(conn.provider)) return false
        const types = providers.get(conn.provider)
        return !types?.length || types.includes(conn.authType)
      })
      const result = await runBoundedSweep(
        items,
        async (conn) => {
          const res = await api.testConnection(conn.id, SWEEP_TIMEOUT_MS, signal)
          return res?.valid === true
        },
        {
          shouldStop: () => state.stop,
          onProgress: (p) => {
            state.summary = { total: items.length, ...p, stopped: false }
          },
        },
      )
      state.summary = { ...result, stopped: result.stopped }
    } catch (error) {
      if (!signal.aborted) notifications.error(error instanceof Error ? error.message : 'Could not load accounts for testing.')
      return
    } finally {
      state.isTesting = false
      state.isStopping = false
      state.stop = false
      state.abort = null
      onRefresh()
    }
    const s = state.summary
    if (!s) return
    const label = TIER_LABELS[tier]
    if (s.stopped) {
      notifications.info(`${label} test stopped: ${s.passed} passed, ${s.failed} failed of ${s.completed}/${s.total} tested.`)
    } else if (s.failed === 0) {
      notifications.success(`${label} tested: ${s.passed} passed of ${s.total}.`)
    } else {
      notifications.info(`${label} tested: ${s.passed} passed, ${s.failed} failed of ${s.total}.`)
    }
  }

  function stopTierTestAll(tier: TierKey) {
    const state = tierSweeps[tier]
    if (!state.isTesting) return
    state.stop = true
    state.isStopping = true
    // Abort the in-flight fetches now: without this, Stop would wait out
    // the backend's 15s probe timeout on every busy worker first.
    state.abort?.abort()
  }
</script>

<div class="flex flex-col gap-8 animate-fade-in">
  {#snippet tierTestControls(tier: TierKey, count: number, emptyTitle: string, title: string)}
    <Button
      size="sm"
      variant="outline"
      onclick={() => runTierTestAll(tier)}
      disabled={tierSweeps[tier].isTesting || count === 0}
      title={count === 0 ? t(emptyTitle) : t(title)}
      class="text-xs w-full sm:w-auto text-text-muted hover:text-text-main"
    >
      <Play class="w-3.5 h-3.5 mr-1 text-text-muted {tierSweeps[tier].isTesting ? 'animate-spin' : ''}" />{tierSweeps[tier].isTesting ? t('Testing...') : t('Test All')}</Button>
    {#if tierSweeps[tier].isTesting}
      <Button
        size="sm"
        variant="outline"
        onclick={() => stopTierTestAll(tier)}
        disabled={tierSweeps[tier].isStopping}
        class="text-xs w-full sm:w-auto text-text-muted hover:text-text-main"
      >
        {tierSweeps[tier].isStopping ? t('Stopping...') : t('Stop')}</Button>
    {/if}
  {/snippet}

  {#snippet tierSummaryBox(summary: TierSweepState['summary'])}
    {#if summary}
      <div class="rounded-lg border border-black/10 bg-black/[0.02] px-3 py-2 text-xs text-text-muted dark:border-white/10 dark:bg-white/[0.03]">
        <div class="flex flex-wrap items-center gap-3">
          <span>Total: {summary.total}</span>
          <span>Completed: {summary.completed}</span>
          <span>Passed: {summary.passed}</span>
          <span>Failed: {summary.failed}</span>
          {#if summary.stopped}
            <span class="text-amber-600 dark:text-amber-400">{t('Stopped')}</span>
          {/if}
        </div>
      </div>
    {/if}
  {/snippet}

  <!-- Search / Filter Bar -->
  <div class="flex flex-col gap-2">
    <div class="relative flex-1 max-w-md">
      <Search class="w-4 h-4 text-text-muted absolute left-3 top-1/2 -translate-y-1/2" />
      <input
        type="text"
        bind:value={searchQuery}
        placeholder={t('Search providers...')}
        class="w-full pl-9 pr-4 py-1.5 text-xs rounded-xl bg-surface border border-border text-text-main placeholder:text-text-muted focus:outline-none focus:border-brand-500 transition-colors"
      />
    </div>
    <div class="flex flex-wrap items-center gap-1.5" role="group" aria-label={t('Filter by status')}>
      <span class="w-14 shrink-0 text-[10px] font-semibold uppercase tracking-wide text-text-muted/70">{t('Status')}</span>
      {#each STATUS_CHIPS as chip (chip.value)}
        <button type="button" class={statusChipClass(statusFilter === chip.value)} onclick={() => (statusFilter = chip.value)} title={t(chip.title)}>
          {#if statusFilter === chip.value}<span class="material-symbols-outlined text-[12px] leading-none">check</span>{/if}
          {t(chip.label)}
        </button>
      {/each}
    </div>
  </div>

  <!-- 1. Custom Providers -->
  <div class="flex flex-col gap-4">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <h2 class="text-lg sm:text-xl font-semibold leading-tight text-text-main">{t('Custom Providers (OpenAI, Anthropic, Embedding)')}</h2>
      <div class="flex flex-col gap-2 sm:flex-row sm:w-auto">
        <Button size="sm" onclick={onAddCustom} class="w-full sm:w-auto">
          <Plus class="w-4 h-4 mr-1" />{t('Add Custom Provider')}</Button>
        {#if onImport}
          <Button size="sm" variant="secondary" onclick={onImport} class="w-full sm:w-auto">
            <Download class="w-4 h-4 mr-1" />{t('Import')}</Button>
        {/if}
        {@render tierTestControls('custom', customConnections, 'No custom provider connections to test', 'Test all custom provider connections')}
      </div>
    </div>

    {@render tierSummaryBox(tierSweeps.custom.summary)}

    {#if customNodes.length === 0}
      <div class="flex items-center justify-center gap-2 py-4 border border-dashed border-border rounded-xl text-text-muted text-xs">
        <Server class="w-4 h-4" />
        <span>{t('No custom providers — use “Add Custom Provider” to register an OpenAI, Anthropic, or embedding endpoint')}</span>
      </div>
    {:else}
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 sm:gap-4 lg:grid-cols-3 xl:grid-cols-4">
        {#each customPage.items as node (node.id)}
          <ProviderCard
            id={node.id}
            name={node.name}
            apiType={node.apiType}
            stats={node.stats}
            onClick={() => onSelectProvider(node.id)}
            onToggleAll={(active) => onToggleAll(node.id, active)}
          />
        {/each}
      </div>
      {#if customPage.pageCount > 1}
        <Pagination page={customPage.page} pageCount={customPage.pageCount} total={customPage.total} noun="provider" onPage={(page) => (pages.custom = page)} />
      {/if}
    {/if}
  </div>

  <!-- 2. OAuth Providers -->
  {#if oauthProviders.length > 0}
    <div class="flex flex-col gap-4">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h2 class="text-lg sm:text-xl font-semibold leading-tight text-text-main">{t('OAuth Providers')}</h2>
        {@render tierTestControls('oauth', oauthConnections, 'No connections to test in this tier', 'Test all connections in this tier')}
      </div>
      {@render tierSummaryBox(tierSweeps.oauth.summary)}
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 sm:gap-4 lg:grid-cols-3 xl:grid-cols-4">
        {#each oauthPage.items as p (p.id)}
          <ProviderCard
            id={p.id}
            name={p.name}
            stats={p.stats}
            onClick={() => onSelectProvider(p.id)}
            onToggleAll={(active) => onToggleAll(p.id, active)}
          />
        {/each}
      </div>
      {#if oauthPage.pageCount > 1}
        <Pagination page={oauthPage.page} pageCount={oauthPage.pageCount} total={oauthPage.total} noun="provider" onPage={(page) => (pages.oauth = page)} />
      {/if}
    </div>
  {/if}

  <!-- 3. Free Tier Providers -->
  {#if freeTierProviders.length > 0}
    <div class="flex flex-col gap-4">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h2 class="text-lg sm:text-xl font-semibold leading-tight text-text-main">{t('Free Tier Providers')}</h2>
        {@render tierTestControls('free', freeTierConnections, 'No connections to test in this tier', 'Test all connections in this tier')}
      </div>
      {@render tierSummaryBox(tierSweeps.free.summary)}
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 sm:gap-4 lg:grid-cols-3 xl:grid-cols-4">
        {#each freePage.items as p (p.id)}
          <ProviderCard
            id={p.id}
            name={p.name}
            stats={p.stats}
            noAuth={p.noAuth}
            onClick={() => onSelectProvider(p.id)}
            onToggleAll={(active) => onToggleAll(p.id, active)}
          />
        {/each}
      </div>
      {#if freePage.pageCount > 1}
        <Pagination page={freePage.page} pageCount={freePage.pageCount} total={freePage.total} noun="provider" onPage={(page) => (pages.free = page)} />
      {/if}
    </div>
  {/if}

  <!-- 4. API Key Providers -->
  {#if apikeyProviders.length > 0}
    <div class="flex flex-col gap-4">
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <h2 class="text-lg sm:text-xl font-semibold leading-tight text-text-main">{t('API Key Providers')}</h2>
        {@render tierTestControls('apikey', apikeyConnections, 'No connections to test in this tier', 'Test all connections in this tier')}
      </div>
      {@render tierSummaryBox(tierSweeps.apikey.summary)}
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 sm:gap-4 lg:grid-cols-3 xl:grid-cols-4">
        {#each apikeyPage.items as p (p.id)}
          <ProviderCard
            id={p.id}
            name={p.name}
            stats={p.stats}
            onClick={() => onSelectProvider(p.id)}
            onToggleAll={(active) => onToggleAll(p.id, active)}
          />
        {/each}
      </div>
      {#if apikeyPage.pageCount > 1}
        <Pagination page={apikeyPage.page} pageCount={apikeyPage.pageCount} total={apikeyPage.total} noun="provider" onPage={(page) => (pages.apikey = page)} />
      {/if}
    </div>
  {/if}
  <!-- 5. Web Cookie Providers -->
  <div class="flex flex-col gap-4">
    <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
      <h2 class="text-lg sm:text-xl font-semibold leading-tight text-text-main">{t('Web Cookie Providers')}</h2>
      <span class="text-xs text-text-muted">{t('browser-session lanes; some are opt-in')}</span>
    </div>
    {#if webCookieProviders.length === 0}
      <p class="text-xs text-text-subtle">{t('No web-cookie providers in the catalog.')}</p>
    {:else}
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 sm:gap-4 lg:grid-cols-3 xl:grid-cols-4">
        {#each webPage.items as p (p.id)}
          <div class="relative">
            {#if p.optInDisabled}
              <span
                class="absolute right-2 top-2 z-10 rounded-full bg-surface-2 text-text-muted font-semibold px-2 py-0.5 text-[10px]"
                title={t('disabled — enable via the Web Cookie Providers dashboard toggle / CLAUDE_WEB_ENABLED')}
              >{t('disabled — enable via dashboard toggle / CLAUDE_WEB_ENABLED')}</span>
            {/if}
            <ProviderCard
              id={p.id}
              name={p.name}
              stats={p.stats}
              onClick={() => onSelectProvider(p.id)}
              onToggleAll={(active) => onToggleAll(p.id, active)}
            />
          </div>
        {/each}
      </div>
      {#if webPage.pageCount > 1}
        <Pagination page={webPage.page} pageCount={webPage.pageCount} total={webPage.total} noun="provider" onPage={(page) => (pages.web = page)} />
      {/if}
    {/if}
  </div>
</div>
