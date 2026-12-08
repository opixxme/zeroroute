<!-- 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script module lang="ts">
  import { t } from '../../lib/i18n.svelte'
  import type { ResolvedPickerExtras } from './pickerExtras'
  let cachedPickerExtras: ResolvedPickerExtras | null = null
</script>

<script lang="ts">
  import { Info, Search, X } from 'lucide-svelte'
  import { api, type Combo, type ConnectionSummary, type ProviderConnection, type ProviderNode } from '../../api/client'
  import ModelPill from './ModelPill.svelte'
  import ProviderArtwork from '../providers/ProviderArtwork.svelte'
  import {
    resolveAliveValues,
    resolveFilteredCombos,
    resolveFilteredGroups,
    resolveModelPickerGroups,
    resolveTestSummary,
    resolveVisiblePickerValues,
  } from './pickerData'
  import { EMPTY_PICKER_EXTRAS, loadPickerExtras } from './pickerExtras'
  import { emailPrivacy, formatEmailLabel } from '../../lib/privacy'
  import { parseSearchQuery } from '../../lib/modelSearchFilter'
  import { pushEscapeHandler } from '../../lib/ui/escapeStack'
  import type { ComboModelTestResults } from './types'

  interface Props {
    isOpen: boolean
    target: 'combo' | 'vision' | 'audio' | 'judge' | 'router'
    connectionSummary?: ConnectionSummary
    combos?: Combo[]
    providerNodes?: ProviderNode[]
    modelAliases?: Record<string, string>
    customModels?: Array<{ providerAlias?: string; id: string; name?: string; type?: string }>
    disabledModels?: Record<string, string[]>
    /** Overrides the batched fetch; the provider page passes its own cache. */
    deprecations?: Record<string, unknown>
    currentComboName?: string
    addedModelValues?: string[]
    onSelect: (modelValue: string) => void
    onDeselect?: (modelValue: string) => void
    /** Batch-select the visible values in one call; falls back to looping onSelect. */
    onSelectAll?: (modelValues: string[]) => void
    /** Batch-deselect the visible values in one call; falls back to looping onDeselect. */
    onDeselectAll?: (modelValues: string[]) => void
    /** Dead/alive probe results for the models probed in this run, keyed by model value. */
    testResults?: ComboModelTestResults
    isTesting?: boolean
    /** True between pressing Stop and the running loop actually ending. */
    isStoppingTest?: boolean
    activeTestModel?: string | null
    /** Probe the models currently visible in the picker, top to bottom in
     * display order (combo target only). The handler skips the ones already
     * in the combo — those read blue, never probed. */
    onTestModels?: (visibleValues: string[]) => void
    /** Stop the draft test in flight — the Stop button next to Test
     * Models, shown while a run is in progress. Aborts the in-flight
     * probe and ends the loop, keeping the partial results probed so far. */
    onStopTestModels?: () => void
    /** Narrow the selection to the models that probed alive. */
    onAddActiveModels?: (aliveValues: string[]) => void
    onClose: () => void
  }

  let {
    isOpen,
    target,
    connectionSummary,
    combos = [],
    providerNodes = [],
    modelAliases,
    customModels,
    disabledModels,
    deprecations,
    currentComboName,
    addedModelValues = [],
    onSelect,
    onDeselect,
    onSelectAll,
    onDeselectAll,
    testResults,
    isTesting = false,
    isStoppingTest = false,
    activeTestModel = null,
    onTestModels,
    onStopTestModels,
    onAddActiveModels,
    onClose,
  }: Props = $props()

  let searchQuery = $state('')
  let parsedQuery = $derived(parseSearchQuery(searchQuery))
  let fetchedExtras = $state<ResolvedPickerExtras>(cachedPickerExtras ?? EMPTY_PICKER_EXTRAS)

  $effect(() => {
    if (!isOpen) return
    const controller = new AbortController()
    searchQuery = ''
    void loadPickerExtras(api, controller.signal).then((extras) => {
      if (controller.signal.aborted) return
      cachedPickerExtras = extras
      fetchedExtras = extras
    })
    return () => controller.abort()
  })

  let nodeConnections = $state<Record<string, ProviderConnection>>({})
  let nodeConnectionsError = $state('')
  $effect(() => {
    if (!isOpen) return
    const ids = new Set((connectionSummary?.groups ?? []).filter((g) => g.total > 0).map((g) => g.provider))
    const nodes = providerNodes.filter((node) => ids.has(node.id))
    const controller = new AbortController()
    nodeConnections = {}
    nodeConnectionsError = ''
    void (async () => {
      const rows: Record<string, ProviderConnection> = {}
      for (const node of nodes) {
        const query = new URLSearchParams({ provider: node.id, page: '1', pageSize: '1', sort: 'priority' })
        try {
          const result = await api.getConnectionPage(query.toString(), controller.signal)
          if (controller.signal.aborted) return
          if (result.connections[0]) rows[node.id] = result.connections[0]
        } catch (err) {
          if (controller.signal.aborted) return
          nodeConnectionsError = `Could not load custom provider metadata: ${err instanceof Error ? err.message : String(err)}`
        }
      }
      if (!controller.signal.aborted) nodeConnections = rows
    })()
    return () => controller.abort()
  })

  // The picker opens over Create/Edit Combo. Registering on the shared stack
  // makes Escape close the picker alone; without it the dialog underneath
  // took the key and closed, leaving the picker floating over nothing.
  $effect(() => {
    if (!isOpen) return
    return pushEscapeHandler(() => onClose())
  })

  let groups = $derived(
    resolveModelPickerGroups((connectionSummary?.groups ?? []).filter((g) => g.total > 0).map((g) => nodeConnections[g.provider] ?? g), providerNodes, {
      modelAliases: modelAliases ?? fetchedExtras.modelAliases,
      customModels: customModels ?? fetchedExtras.customModels,
      disabledModels: disabledModels ?? fetchedExtras.disabledModels,
      deprecations: deprecations ?? fetchedExtras.deprecations,
      syncedModels: fetchedExtras.syncedModels,
    })
  )
  let filteredCombos = $derived(
    resolveFilteredCombos(combos, currentComboName, searchQuery, target)
  )
  let filteredGroups = $derived(resolveFilteredGroups(groups, searchQuery, target))

  // "Select all" applies to exactly what is on screen: the filtered combos
  // plus the filtered provider models, in display order. Judge/router pick a
  // single model and close on select, so the bulk action is hidden there.
  let canSelectAll = $derived(target === 'combo' || target === 'vision' || target === 'audio')
  let visibleValues = $derived(resolveVisiblePickerValues(filteredCombos, filteredGroups))
  let allVisibleSelected = $derived(
    visibleValues.length > 0 && visibleValues.every((v) => addedModelValues.includes(v))
  )

  // Testing lives in the picker for the combo target only: vision/audio
  // adapters save on every toggle, and judge/router pick a single model and
  // close, so there is no draft list to probe there.
  let canTest = $derived(target === 'combo' && !!onTestModels)
  // The summary counts the current run's results: the run covers the visible
  // models, so a result for a model not (yet) in the combo still counts.
  let testSummary = $derived(resolveTestSummary(testResults ?? {}))
  let aliveValues = $derived(resolveAliveValues(testResults ?? {}))
  // What a run would actually probe: the visible models not already in the
  // combo. The ones already in read blue and are skipped, so when every
  // visible model is already in there is nothing to test.
  let testableValues = $derived(visibleValues.filter((v) => !addedModelValues.includes(v)))

  function handleAddActiveModels() {
    if (!onAddActiveModels || aliveValues.length === 0) return
    onAddActiveModels(aliveValues)
  }

  function handleSelectAllToggle() {
    if (visibleValues.length === 0) return
    if (allVisibleSelected) {
      if (onDeselectAll) {
        onDeselectAll(visibleValues)
      } else if (onDeselect) {
        for (const val of visibleValues) onDeselect(val)
      }
      return
    }
    const missing = visibleValues.filter((v) => !addedModelValues.includes(v))
    if (missing.length === 0) return
    if (onSelectAll) {
      onSelectAll(missing)
    } else {
      // One synchronous loop: Svelte batches the state updates into a single
      // render, so selecting thousands of pills costs one pass, not one per item.
      for (const val of missing) onSelect(val)
    }
  }

  function handleToggle(val: string) {
    if (addedModelValues.includes(val)) {
      if (onDeselect) {
        onDeselect(val)
      } else {
        onSelect(val)
      }
    } else {
      onSelect(val)
    }
  }

  function clearSearch() {
    searchQuery = ''
  }
</script>

{#if isOpen}
  <div class="fixed inset-0 z-[70] flex items-center justify-center p-4">
    <!-- Overlay -->
    <div class="absolute inset-0 bg-black/50 backdrop-blur-[2px] fade-in" onclick={onClose} aria-hidden="true"></div>

    <div
      class="relative w-full max-w-md bg-surface border border-border-subtle rounded-[14px] shadow-[var(--shadow-elev)] fade-in overflow-hidden flex flex-col max-h-[85vh] z-10 p-4!"
      role="dialog"
      aria-modal="true"
    >
      <!-- Header (traffic lights + title) -->
      <div class="flex items-center justify-between p-2 border-b border-border-subtle -m-4 mb-4">
        <div class="flex items-center">
          <div class="hidden md:flex items-center gap-2 mr-4 ml-2">
            <button
              type="button"
              onclick={onClose}
              aria-label={t('Close')}
              title={t('Close')}
              class="w-4 h-4 rounded-full bg-[#FF5F56] hover:brightness-90 transition-all cursor-pointer flex items-center justify-center"
            >
              <span class="text-[9px] font-bold text-white leading-none">✕</span>
            </button>
            <div class="w-4 h-4 rounded-full bg-surface-3 cursor-not-allowed"></div>
            <div class="w-4 h-4 rounded-full bg-surface-3 cursor-not-allowed"></div>
          </div>
          <h2 class="text-lg font-semibold text-text-main">
            {target === 'vision'
              ? 'Add Vision Model'
              : target === 'audio'
                ? 'Add Audio Model'
                : target === 'judge'
                  ? 'Select Judge Model'
                  : target === 'router'
                    ? 'Select System One Router'
                    : 'Add Model to Combo'}
          </h2>
        </div>
        <button
          type="button"
          onclick={onClose}
          aria-label={t('Close')}
          class="md:hidden p-1.5 rounded-[10px] text-text-muted hover:bg-surface-2 hover:text-text-main transition-colors"
        >
          <X class="w-4 h-4" />
        </button>
      </div>
      {#if nodeConnectionsError}
        <p role="alert" class="mb-3 text-xs text-red-500">{nodeConnectionsError}</p>
      {/if}

      <!-- Info bar -->
      <div class="flex items-center gap-2 mb-3 px-2.5 py-2 bg-brand-500/10 border border-brand-500/20 rounded-lg text-xs text-text-muted">
        <Info class="w-3.5 h-3.5 text-brand-500 shrink-0" />
        <span>{t('Click to add, click again to remove. Changes are saved automatically.')}</span>
      </div>

      <!-- Search -->
      <div class="mb-3">
        <div class="relative">
          <Search class="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-text-muted pointer-events-none" />
          <input
            type="text"
            placeholder={t('Search models (e.g. claude -haiku, !embed, /regex/)...')}
            bind:value={searchQuery}
            class="w-full bg-surface border border-border rounded pl-8 pr-24 py-1.5 text-xs text-text-main placeholder:text-text-muted focus:outline-none focus:ring-1 focus:ring-brand-500/50"
          />
          <div class="absolute right-2 top-1/2 -translate-y-1/2 flex items-center gap-1">
            {#if parsedQuery.isRegex}
              <span class="text-[10px] px-1 py-0.2 rounded bg-brand-500/10 text-brand-600 dark:text-brand-400 font-mono font-medium">regex</span>
            {:else if parsedQuery.negativeTerms.length > 0}
              <span class="text-[10px] px-1 py-0.2 rounded bg-amber-500/10 text-amber-700 dark:text-amber-400 font-mono font-medium">{t('!exclude')}</span>
            {/if}
            {#if searchQuery}
              <button
                type="button"
                onclick={clearSearch}
                aria-label={t('Clear search')}
                class="p-1 rounded text-text-muted hover:text-text-main hover:bg-surface-2 transition-colors"
              >
                <X class="w-3.5 h-3.5" />
              </button>
            {/if}
          </div>
        </div>
      </div>

      <!-- Test models + select all visible -->
      {#if canTest || (canSelectAll && visibleValues.length > 0)}
        <div class="flex items-center justify-between gap-2 mb-2">
          <div class="flex items-center gap-2 min-w-0 flex-wrap">
            {#if canTest}
              <button
                type="button"
                disabled={testableValues.length === 0 || isTesting}
                onclick={() => onTestModels?.(visibleValues)}
                class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-xs font-medium text-text-muted hover:text-text-main hover:bg-black/5 dark:hover:bg-white/5 transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed shrink-0 whitespace-nowrap"
                title={visibleValues.length === 0
                  ? t('No models to test')
                  : testableValues.length === 0
                    ? t('All visible models are already in the combo')
                    : isTesting
                      ? t('Testing draft models...')
                      : t('Test visible models (Dead/Alive check)')}
              >
                {#if isTesting}
                  <span class="material-symbols-outlined animate-spin text-[13px] text-brand-500 shrink-0">progress_activity</span>
                {:else}
                  <span class="material-symbols-outlined text-[13px] shrink-0">play_circle</span>
                {/if}
                <span>{isTesting ? t('Testing...') : t('Test Models')}</span>
              </button>
              {#if isTesting}
                <!-- Stop: aborts the in-flight probe and ends the run,
                     keeping the partial results. Disabled once pressed,
                     until the loop actually ends and Test comes back. -->
                <button
                  type="button"
                  disabled={isStoppingTest}
                  onclick={() => onStopTestModels?.()}
                  class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-xs font-medium text-rose-600 hover:text-rose-700 hover:bg-rose-500/10 dark:text-rose-400 dark:hover:text-rose-300 transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed shrink-0 whitespace-nowrap"
                  title={t('Stop')}
                >
                  <span class="material-symbols-outlined text-[13px] shrink-0">stop</span>
                  <span>{isStoppingTest ? 'Stopping...' : t('Stop')}</span>
                </button>
              {/if}
              {#if testSummary.total > 0}
                <span class="inline-flex items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-medium bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 shrink-0 whitespace-nowrap">
                  {testSummary.alive}/{testSummary.total} Alive
                </span>
                <button
                  type="button"
                  disabled={aliveValues.length === 0 || isTesting}
                  onclick={handleAddActiveModels}
                  class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-xs font-medium text-brand-500 hover:bg-brand-500/10 transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed shrink-0 whitespace-nowrap"
                  title={aliveValues.length === 0
                    ? t('No active models — every tested model is dead')
                    : t('Add only the models that tested alive to the combo')}
                >
                  <span class="material-symbols-outlined text-[13px] shrink-0">check_circle</span>
                  <span>{t('Add active models')} ({aliveValues.length})</span>
                </button>
              {/if}
            {/if}
          </div>
          {#if canSelectAll && visibleValues.length > 0}
            <button
              type="button"
              onclick={handleSelectAllToggle}
              class="text-xs font-medium text-brand-500 hover:text-brand-600 hover:underline transition-colors cursor-pointer shrink-0"
            >
              {allVisibleSelected ? t('Unselect all') : t('Select all')} ({visibleValues.length})
            </button>
          {/if}
        </div>
      {/if}

      <!-- Categories & Models List -->
      <div class="max-h-[400px] overflow-y-auto space-y-3 custom-scrollbar">
        <!-- Combos section - always first -->
        {#if filteredCombos.length > 0}
          <div>
            <div class="flex items-center gap-1.5 mb-1.5 sticky top-0 bg-surface py-0.5 z-10">
              <span class="text-xs font-medium text-brand-500">{t('Combos')}</span>
              <span class="text-[10px] text-text-muted">({filteredCombos.length})</span>
            </div>
            <div class="flex flex-wrap gap-1.5">
              {#each filteredCombos as combo (combo.id)}
                <ModelPill
                  label={combo.name}
                  value={combo.name}
                  isAdded={addedModelValues.includes(combo.name)}
                  testOk={testResults?.[combo.name]?.ok}
                  testActive={isTesting && activeTestModel === combo.name}
                  testLatencyMs={testResults?.[combo.name]?.latencyMs}
                  testError={testResults?.[combo.name]?.error}
                  testSkipped={target === 'combo' && addedModelValues.includes(combo.name)}
                  onToggle={handleToggle}
                />
              {/each}
            </div>
          </div>
        {/if}

        <!-- Provider sections -->
        {#each filteredGroups as group (group.id)}
          <div>
            <div class="flex items-center gap-1.5 mb-1.5 sticky top-0 bg-surface py-0.5 z-10">
              <ProviderArtwork
                id={group.id}
                alt={group.name}
                class="w-3.5 h-3.5 object-contain rounded-sm text-[9px] leading-none font-semibold"
              />
              <span class="text-xs font-medium text-brand-500">
                {formatEmailLabel(group.name, $emailPrivacy)}
              </span>
              <span class="text-[10px] text-text-muted">
                ({group.models.length})
              </span>
            </div>
            <div class="flex flex-wrap gap-1.5">
              {#each group.models as model (model.value)}
                <ModelPill
                  label={model.name}
                  value={model.value}
                  isAdded={addedModelValues.includes(model.value)}
                  vision={model.caps.vision}
                  reasoning={model.caps.reasoning}
                  deprecated={model.deprecated}
                  testOk={testResults?.[model.value]?.ok}
                  testActive={isTesting && activeTestModel === model.value}
                  testLatencyMs={testResults?.[model.value]?.latencyMs}
                  testError={testResults?.[model.value]?.error}
                  testSkipped={target === 'combo' && addedModelValues.includes(model.value)}
                  onToggle={handleToggle}
                />
              {/each}
            </div>
          </div>
        {/each}

        {#if filteredCombos.length === 0 && filteredGroups.length === 0}
          <div class="text-center py-4 text-text-muted">
            <Search class="w-6 h-6 mx-auto mb-1 opacity-50" />
            <p class="text-xs">{t('No models found')}</p>
          </div>
        {/if}
      </div>
    </div>
  </div>
{/if}
