<!-- 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { t } from '../../lib/i18n.svelte'
  import { Check, Layers, Search, X } from 'lucide-svelte'
  import { notifications } from '../../lib/notifications'
  import { api, type Combo, type ConnectionSummary, type ProviderNode, type SmartRule } from '../../api/client'
  import {
    clearJudgeModel,
    comboStrategyOptions,
    getComboModels,
    parseCapacityAdapterSettings,
    updateComboStrategy,
    updateFirstTokenGrace,
    updateFirstTokenTimeout,
    updateJudgeModel,
    updateRouterModel,
    updateSmartPolicy,
    type CapacityAdapterState,
    type ComboModelTestResults,
    type ComboStrategyInfo
  } from './types'
  import SmartPolicyModal from './SmartPolicyModal.svelte'
  import Button from '../../lib/ui/Button.svelte'
  import Card from '../../lib/ui/Card.svelte'
  import ComboCard from './ComboCard.svelte'
  import CombosHeader from './CombosHeader.svelte'
  import CreateComboModal from './CreateComboModal.svelte'
  import ModelPickerModal from './ModelPickerModal.svelte'
  import { removeDeadDraftModels, isStoppedProbeError } from './pickerData'
  import CapacityAdapterSection from './CapacityAdapterSection.svelte'
  import ConfirmModal from '../../lib/ui/ConfirmModal.svelte'
  import { copyToClipboard } from '../../lib/clipboard'
  import { pushEscapeHandler } from '../../lib/ui/escapeStack'
  interface Props {
    combos?: Combo[]
    connectionSummary?: ConnectionSummary
    providerNodes?: ProviderNode[]
    onRefresh: () => void
    isCreatingOpen?: boolean
  }

  let {
    combos = [],
    connectionSummary,
    providerNodes = [],
    onRefresh,
    isCreatingOpen = $bindable(false),
  }: Props = $props()

  // Upstream parity (combos page.js fetchData): webSearch/webFetch combos
  // (notably search-combo) live under media-providers/web, not here. The
  // auto-generated kinds are llm combos too and stay visible here.
  function isLlmCombo(c: Combo): boolean {
    if (c.kind && c.kind !== 'llm' && !c.kind.startsWith('auto-')) return false
    if (c.name === 'search-combo' || c.name.startsWith('search-combo-')) return false
    return true
  }
  let llmCombos = $derived(combos.filter(isLlmCombo))

  let comboStrategies = $state<Record<string, ComboStrategyInfo>>({})
  let capacityAdapter = $state<CapacityAdapterState>({
    vision: { enabled: true, roundRobin: false, models: ['ag/gemini-3.8-flash-high'] },
    audioInput: { enabled: true, roundRobin: false, models: [] },
  })
  // Upstream #4576: the inherit option has to name what it inherits, and an
  // inheriting combo still routes with the global mode, so the value has to be
  // here even though nothing else on this page reads it.
  let globalComboStrategy = $state('first-model')
  let copiedId = $state<string | null>(null)

  // Edit / Create Modal state
  let editingCombo = $state<Combo | null>(null)
  let modalModels = $state<string[]>([])
  let isSavingCombo = $state(false)
  let comboSaveError = $state('')
  let modalNameResetKey = $state(0)

  // Model Picker Modal state
  let showModelPicker = $state(false)
  let modelPickerTarget = $state<'combo' | 'vision' | 'audio' | 'judge' | 'router'>('combo')
  let policyCombo = $state<Combo | null>(null)

  // Draft model testing lives here (moved from CreateComboModal) so both
  // Test Models buttons — the picker's and the restored edit modal header —
  // write to the same shared state, and the results show back in the edit
  // modal's rows. The picker probes the models currently visible in it, top
  // to bottom in display order; the edit modal probes the combo's own list.
  let isTestingDraft = $state(false)
  let draftTestResults = $state<ComboModelTestResults>({})
  let draftActiveModel = $state<string | null>(null)
  // Stop for the draft test: `draftTestAbort` kills the in-flight probe
  // fetch the moment Stop is pressed (otherwise Stop would wait out the
  // backend's 45s probe cap), and `isStoppingDraft` marks the run as
  // stopping so the aborted probe carries no verdict instead of a red
  // badge. Shared like the rest of the draft-test state, so Stop in
  // either modal halts the one running loop.
  let isStoppingDraft = $state(false)
  let draftTestAbort: AbortController | null = null

  // Confirm Delete Modal state (upstream confirmState parity). Carries the ids
  // to remove.
  let confirmState = $state<{ name: string; ids: string[] } | null>(null)

  // Selection drives the bulk bar below the list, matching upstream: a checkbox
  // per card plus a "Select all" that names the count, and bulk strategy /
  // delete / clear actions that only exist while something is selected. The
  // Set is re-created on every change so Svelte 5 sees it (mutating in place is
  // not tracked).
  let selectedIds = $state<Set<string>>(new Set())

  // Upstream 9b4ea9eb: the list takes a search box filtering on the combo name
  // and its member model ids, case-insensitively, so both "deepseek" and
  // "deepseek-v4.1-flash" find the right rows.
  let searchQuery = $state('')
  let normalizedQuery = $derived(searchQuery.trim().toLowerCase())
  let testingCombos = $state<Record<string, boolean>>({})
  let comboTestResults = $state<
    Record<
      string,
      {
        results?: Record<string, { ok: boolean; latencyMs: number; error?: string }>
        summary?: { total: number; alive: number; dead: number }
        activeModel?: string | null
      }
    >
  >({})

  async function handleTestCombo(combo: Combo) {
    if (!combo?.id || testingCombos[combo.id]) return
    const models = getComboModels(combo)
    if (models.length === 0) return

    testingCombos[combo.id] = true
    const currentResults: Record<string, { ok: boolean; latencyMs: number; error?: string }> = {}

    try {
      for (const model of models) {
        comboTestResults[combo.id] = {
          ...comboTestResults[combo.id],
          activeModel: model,
        }

        try {
          const res = await api.testComboModels(combo.id, { models: [model], kind: combo.kind || 'llm' })
          if (res?.results?.[0]) {
            currentResults[model] = res.results[0]
          } else {
            currentResults[model] = {
              ok: false,
              latencyMs: 0,
              error: 'Failed',
            }
          }
        } catch (err) {
          currentResults[model] = {
            ok: false,
            latencyMs: 0,
            error: err instanceof Error ? err.message : String(err),
          }
        }

        const alive = Object.values(currentResults).filter((r) => r.ok).length
        const totalTested = Object.values(currentResults).length
        comboTestResults[combo.id] = {
          results: { ...currentResults },
          summary: {
            total: models.length,
            alive,
            dead: totalTested - alive,
          },
        }
      }
    } finally {
      testingCombos[combo.id] = false
      if (comboTestResults[combo.id]) {
        comboTestResults[combo.id].activeModel = null
      }
    }
  }
  let filteredCombos = $derived(
    normalizedQuery
      ? llmCombos.filter(
          (c) =>
            (c.name || '').toLowerCase().includes(normalizedQuery) ||
            getComboModels(c).some((m) => m.toLowerCase().includes(normalizedQuery))
        )
      : llmCombos
  )

  function toggleSelect(combo: Combo) {
    const next = new Set(selectedIds)
    if (next.has(combo.id)) next.delete(combo.id)
    else next.add(combo.id)
    selectedIds = next
  }

  let selectedCombos = $derived(llmCombos.filter((c) => selectedIds.has(c.id)))
  // Select-all follows the search: with a query active it must only reach the
  // rows on screen, otherwise a bulk Delete would take out hidden combos.
  let allSelected = $derived(
    filteredCombos.length > 0 && filteredCombos.every((c) => selectedIds.has(c.id))
  )

  function toggleSelectAll() {
    selectedIds = allSelected ? new Set() : new Set(filteredCombos.map((c) => c.id))
  }

  function clearSelection() {
    selectedIds = new Set()
  }

  async function loadSettings() {
    try {
      const s = await api.getSettings()
      if (s?.comboStrategies && typeof s.comboStrategies === 'object') {
        comboStrategies = s.comboStrategies as Record<string, ComboStrategyInfo>
      }
      if (typeof s?.comboStrategy === 'string') {
        globalComboStrategy = s.comboStrategy
      }
      if (s?.capacityAdapter && typeof s.capacityAdapter === 'object') {
        capacityAdapter = parseCapacityAdapterSettings(s.capacityAdapter as Record<string, unknown>)
      }
    } catch (e) {
      console.error('Failed to load settings:', e)
    }
  }

  $effect(() => { loadSettings() })
  // Reset the create form once per open. Unguarded, this looped forever: the
  // effect bumps `modalNameResetKey`, which the `{#key}` block below reads, that
  // block re-creates CreateComboModal, and that re-queues the effect. Svelte
  // aborted the flush with effect_update_depth_exceeded after 1000 rounds, so
  // "Add Model" never opened the picker at all.
  let createSessionOpen = $state(false)
  $effect(() => {
    if (!isCreatingOpen) {
      createSessionOpen = false
      return
    }
    if (editingCombo || createSessionOpen) return
    createSessionOpen = true
    modalModels = []
    modalNameResetKey += 1
  })

  function copyName(name: string, id: string) {
    copyToClipboard(name)
    copiedId = id
    setTimeout(() => {
      if (copiedId === id) copiedId = null
    }, 2000)
  }

  // saveComboStrategies writes only the entries that changed since the last
  // render: the settings endpoint merges per combo, so another tab's unrelated
  // edit survives. A removed entry travels as null, the tombstone the server
  // deletes on.
  async function saveComboStrategies(next: Record<string, ComboStrategyInfo>) {
    const patch: Record<string, ComboStrategyInfo | null> = {}
    for (const [name, info] of Object.entries(next)) {
      if (JSON.stringify(comboStrategies[name]) !== JSON.stringify(info)) patch[name] = info
    }
    for (const name of Object.keys(comboStrategies)) {
      if (!(name in next)) patch[name] = null
    }
    comboStrategies = next
    if (Object.keys(patch).length === 0) return
    await api.patchSettings({ comboStrategies: patch })
  }

  async function handleSetStrategy(combo: Combo, newStrategy: string) {
    const updated = updateComboStrategy(comboStrategies, combo.name, newStrategy)
    try {
      // The strategy lives in settings.comboStrategies, never on the combo row.
      await saveComboStrategies(updated)
      onRefresh()
    } catch (e) {
      console.error('Failed to update combo strategy:', e)
    }
  }
  // Respect stored order lives beside the strategy dropdown because it
  // modifies how that strategy behaves: the rotation is skipped and the
  // stored list is walked as-is. The capability reorder still runs, so a
  // request that needs vision floats a capable model to the front.
  async function handleToggleStoredOrder(combo: Combo, respect: boolean) {
    const updated = { ...comboStrategies }
    updated[combo.name] = { ...(updated[combo.name] || {}), respectStoredOrder: respect }
    try {
      await saveComboStrategies(updated)
      onRefresh()
    } catch (e) {
      console.error('Failed to update stored-order flag:', e)
    }
  }

  async function handleSetResponseTimeout(combo: Combo, timeoutMs: number) {
    const previous = comboStrategies
    const updated = updateFirstTokenTimeout(comboStrategies, combo.name, timeoutMs)
    if (updated === previous) return
    try {
      await saveComboStrategies(updated)
    } catch (e) {
      if (comboStrategies === updated) comboStrategies = previous
      console.error('Failed to update model response timeout:', e)
    }
  }

  async function handleSetJudge(comboName: string, judgeModel: string) {
    const updated = updateJudgeModel(comboStrategies, comboName, judgeModel)
    try {
      await saveComboStrategies(updated)
    } catch (e) {
      console.error('Failed to update judge model:', e)
    }
  }

  async function clearJudge(comboName: string) {
    const updated = clearJudgeModel(comboStrategies, comboName)
    try {
      await saveComboStrategies(updated)
    } catch (e) {
      console.error('Failed to clear judge:', e)
    }
  }

  async function handleSetRouterModel(comboName: string, routerModel: string) {
    const updated = updateRouterModel(comboStrategies, comboName, routerModel)
    try {
      await saveComboStrategies(updated)
    } catch (e) {
      console.error('Failed to set smart router model:', e)
    }
  }

  async function handleSaveSmartPolicy(
    comboName: string,
    cfg: { smartPolicy: string; sessionSticky: boolean; confidenceThreshold: number; routerModel: string }
  ) {
    let updated = updateSmartPolicy(comboStrategies, comboName, cfg)
    updated = updateRouterModel(updated, comboName, cfg.routerModel || '')
    try {
      await saveComboStrategies(updated)
    } catch (e) {
      console.error('Failed to save smart policy:', e)
    }
  }

  /** This combo's member models, for the policy modal's router suggestions. */
  let policyComboModels = $derived.by(() => {
    if (!policyCombo?.models) return [] as string[]
    try {
      const parsed = JSON.parse(policyCombo.models)
      return Array.isArray(parsed) ? parsed.filter((m): m is string => typeof m === 'string') : []
    } catch {
      return [] as string[]
    }
  })

  async function saveCapacityAdapter(next: CapacityAdapterState) {
    capacityAdapter = next
    try {
      await api.patchSettings({ capacityAdapter: next })
    } catch (e) {
      console.error('Failed to update capacity adapter:', e)
    }
  }

  function openCreateModal() {
    editingCombo = null
    modalModels = []
    comboSaveError = ''
    isCreatingOpen = true
  }
  function openEditModal(combo: Combo) {
    editingCombo = combo
    modalModels = [...getComboModels(combo)]
    comboSaveError = ''
    isCreatingOpen = true
  }
  function closeModal() {
    isCreatingOpen = false
    editingCombo = null
    comboSaveError = ''
  }

  async function handleSaveCombo(
    name: string,
    models: string[],
    matchRules: SmartRule[],
    timeoutMs: number,
    graceMs: number | undefined,
    budgetUsd: number | null,
    budgetPeriod: string
  ) {
    isSavingCombo = true
    comboSaveError = ''
    try {
      // The ceiling is always written (empty = clear): the modal seeds the
      // stored value, so an untouched save is a no-op and a cleared input
      // genuinely removes the ceiling.
      const budgetLimitUsd = budgetUsd == null ? 0 : budgetUsd
      if (editingCombo) {
        // updatedAt is the optimistic-lock version the card loaded: sending it
        // makes a second tab's save a 409 instead of a silent overwrite. The
        // response carries the version the row now has.
        const saved = await api.updateCombo(editingCombo.id, {
          name,
          models,
          matchRules,
          budgetLimitUsd,
          budgetPeriod,
          updatedAt: editingCombo.updatedAt
        })
        if (saved?.updatedAt) editingCombo = { ...editingCombo, updatedAt: saved.updatedAt }
      } else {
        await api.createCombo({ name, models, strategy: 'fallback', matchRules, budgetLimitUsd, budgetPeriod })
      }
      // Strategies are keyed by combo name, so the timeout and grace are
      // written under the saved name, in one patch, and only when they differ
      // from what is stored: a plain save must not create an empty strategy row.
      const stored = comboStrategies[name]
      if ((stored?.firstTokenTimeoutMs ?? 0) !== timeoutMs || stored?.firstTokenGraceMs !== graceMs) {
        const updated = updateFirstTokenGrace(
          updateFirstTokenTimeout(comboStrategies, name, timeoutMs),
          name,
          graceMs
        )
        await saveComboStrategies(updated)
      }
      closeModal()
      onRefresh()
    } catch (e) {
      // A refused write (the name already addresses a combo, a model alias or
      // a custom model id) must be visible, or the guard looks inert.
      comboSaveError = e instanceof Error ? e.message : String(e)
      console.error('Failed to save combo:', e)
    } finally {
      isSavingCombo = false
    }
  }

  // Applying the rules on demand covers what no model write announces: a
  // catalogue sync that published new models, or a restore.
  let isReconciling = $state(false)

  // N18b arena: one prompt against up to six combo members, answered in a
  // grid so a model choice can be compared on real output.
  let arenaPrompt = $state('')
  let arenaMembers = $state<string[]>([])
  let arenaRunning = $state(false)
  let arenaResults = $state<
    { member: string; model?: string; content?: string; latencyMs?: number; tokens?: number; error?: string; skipped?: string }[]
  >([])
  let arenaError = $state('')

  // Arena member picker popup: the inline pill list grew too tall with many
  // combos, so selection moved behind a single button into one popup.
  let showArenaPicker = $state(false)
  let arenaSearch = $state('')

  const filteredArenaCandidates = $derived.by(() => {
    const q = arenaSearch.trim().toLowerCase()
    if (!q) return arenaCandidates
    return arenaCandidates.filter((c) => c.toLowerCase().includes(q))
  })

  // Escape closes only the arena picker; the shared stack keeps it from
  // closing a dialog underneath (same pattern as ModelPickerModal).
  $effect(() => {
    if (!showArenaPicker) return
    return pushEscapeHandler(() => {
      showArenaPicker = false
    })
  })

  const arenaCandidates = $derived.by(() => {
    const seen = new Set<string>()
    const out: string[] = []
    for (const combo of combos) {
      for (const m of getComboModels(combo)) {
        if (!seen.has(m)) {
          seen.add(m)
          out.push(m)
        }
      }
    }
    return out
  })

  function toggleArenaMember(member: string) {
    const at = arenaMembers.indexOf(member)
    if (at >= 0) {
      arenaMembers = arenaMembers.filter((m) => m !== member)
    } else if (arenaMembers.length < 6) {
      arenaMembers = [...arenaMembers, member]
    } else {
      notifications.error(t('You can compare up to 6 members.'))
    }
  }

  async function runArena() {
    if (!arenaPrompt.trim()) {
      notifications.error('Write the prompt first.')
      return
    }
    if (arenaMembers.length === 0) {
      notifications.error('Pick at least one member to compare.')
      return
    }
    arenaRunning = true
    arenaError = ''
    arenaResults = []
    try {
      const res = await api.runArena({ prompt: arenaPrompt.trim(), members: arenaMembers })
      arenaResults = res.results
    } catch (e) {
      arenaError = e instanceof Error ? e.message : String(e)
    } finally {
      arenaRunning = false
    }
  }
  let reconcileNote = $state('')
  async function handleReconcile() {
    isReconciling = true
    reconcileNote = ''
    try {
      const res = await api.reconcileCombos()
      const parts: string[] = [`${res.reconciled} combo${res.reconciled === 1 ? '' : 's'} updated`]
      if (res.added?.length) parts.push(`+${res.added.length} added`)
      if (res.removed?.length) parts.push(`-${res.removed.length} removed`)
      reconcileNote = parts.join(' · ')
      onRefresh()
    } catch (e) {
      reconcileNote = e instanceof Error ? e.message : String(e)
      console.error('Failed to reconcile combos:', e)
    } finally {
      isReconciling = false
    }
  }

  function openModelPicker(target: 'combo' | 'vision' | 'audio' | 'judge' | 'router') {
    modelPickerTarget = target
    showModelPicker = true
  }

  let addedModelValues = $derived.by(() => {
    if (modelPickerTarget === 'combo') return modalModels
    if (modelPickerTarget === 'vision') return capacityAdapter.vision.models
    if (modelPickerTarget === 'audio') return capacityAdapter.audioInput.models
    if (modelPickerTarget === 'judge') {
      const judge = editingCombo?.name ? comboStrategies[editingCombo.name]?.judgeModel : undefined
      return judge ? [judge] : []
    }
    if (modelPickerTarget === 'router') {
      const router = editingCombo?.name ? comboStrategies[editingCombo.name]?.routerModel : undefined
      return router ? [router] : []
    }
    return []
  })

  function handleSelectModel(val: string) {
    if (modelPickerTarget === 'combo') {
      if (!modalModels.includes(val)) modalModels = [...modalModels, val]
    } else if (modelPickerTarget === 'vision') {
      const cur = capacityAdapter.vision.models
      if (!cur.includes(val)) {
        saveCapacityAdapter({ ...capacityAdapter, vision: { ...capacityAdapter.vision, models: [...cur, val] } })
      }
    } else if (modelPickerTarget === 'audio') {
      const cur = capacityAdapter.audioInput.models
      if (!cur.includes(val)) {
        saveCapacityAdapter({ ...capacityAdapter, audioInput: { ...capacityAdapter.audioInput, models: [...cur, val] } })
      }
    } else if (modelPickerTarget === 'judge' && editingCombo) {
      handleSetJudge(editingCombo.name, val)
      showModelPicker = false
    } else if (modelPickerTarget === 'router' && editingCombo) {
      handleSetRouterModel(editingCombo.name, val)
      showModelPicker = false
    }
  }

  function handleDeselectModel(val: string) {
    if (modelPickerTarget === 'combo') {
      modalModels = modalModels.filter((m) => m !== val)
    } else if (modelPickerTarget === 'vision') {
      const cur = capacityAdapter.vision.models
      saveCapacityAdapter({ ...capacityAdapter, vision: { ...capacityAdapter.vision, models: cur.filter((m) => m !== val) } })
    } else if (modelPickerTarget === 'audio') {
      const cur = capacityAdapter.audioInput.models
      saveCapacityAdapter({ ...capacityAdapter, audioInput: { ...capacityAdapter.audioInput, models: cur.filter((m) => m !== val) } })
    } else if (modelPickerTarget === 'judge' && editingCombo) {
      clearJudge(editingCombo.name)
      showModelPicker = false
    } else if (modelPickerTarget === 'router' && editingCombo) {
      handleSetRouterModel(editingCombo.name, '')
      showModelPicker = false
    }
  }

  // Batch counterparts of handleSelectModel/handleDeselectModel for the
  // picker's "select all" action: one state write per target instead of one
  // per model, so selecting thousands of pills costs a single render.
  function handleSelectAllModels(values: string[]) {
    if (modelPickerTarget === 'combo') {
      modalModels = [...new Set([...modalModels, ...values])]
    } else if (modelPickerTarget === 'vision') {
      const cur = capacityAdapter.vision.models
      const merged = [...new Set([...cur, ...values])]
      if (merged.length !== cur.length) {
        saveCapacityAdapter({ ...capacityAdapter, vision: { ...capacityAdapter.vision, models: merged } })
      }
    } else if (modelPickerTarget === 'audio') {
      const cur = capacityAdapter.audioInput.models
      const merged = [...new Set([...cur, ...values])]
      if (merged.length !== cur.length) {
        saveCapacityAdapter({ ...capacityAdapter, audioInput: { ...capacityAdapter.audioInput, models: merged } })
      }
    }
    // judge/router pick a single model; the picker hides the bulk action there.
  }

  function handleDeselectAllModels(values: string[]) {
    const drop = new Set(values)
    if (modelPickerTarget === 'combo') {
      modalModels = modalModels.filter((m) => !drop.has(m))
    } else if (modelPickerTarget === 'vision') {
      const cur = capacityAdapter.vision.models
      saveCapacityAdapter({ ...capacityAdapter, vision: { ...capacityAdapter.vision, models: cur.filter((m) => !drop.has(m)) } })
    } else if (modelPickerTarget === 'audio') {
      const cur = capacityAdapter.audioInput.models
      saveCapacityAdapter({ ...capacityAdapter, audioInput: { ...capacityAdapter.audioInput, models: cur.filter((m) => !drop.has(m)) } })
    }
  }

  // Probes the given draft models one at a time so the active model can be
  // shown while it runs. The combo id is the saved row's when editing,
  // 'draft' while creating — the same call the old header button made. The
  // results are shared state: both the picker button and the restored edit
  // modal header button write here, and both read the same rows/badge.
  async function runDraftModelTests(targets: string[]) {
    if (targets.length === 0 || isTestingDraft) return
    isTestingDraft = true
    isStoppingDraft = false
    draftActiveModel = null
    draftTestAbort = new AbortController()
    const signal = draftTestAbort.signal
    // Clear previous results for a fresh run
    draftTestResults = {}
    try {
      for (const model of targets) {
        // Cooperative stop: no new probe starts after Stop — the loop
        // ends here and the partial results above stay as they are.
        if (signal.aborted) break
        draftActiveModel = model
        try {
          const res = await api.testComboModels(editingCombo?.id || 'draft', { models: [model], kind: 'llm' }, signal)
          const r = res.results?.find((x) => x.model === model)
          if (r) {
            draftTestResults[model] = { ok: r.ok, latencyMs: r.latencyMs, error: r.error }
          } else {
            draftTestResults[model] = { ok: false, latencyMs: 0, error: 'No result' }
          }
        } catch (e) {
          if (isStoppedProbeError(e, isStoppingDraft)) {
            // Stopped mid-probe: the model was never tested, so it keeps
            // no result instead of a red badge, and the loop ends.
            break
          }
          draftTestResults[model] = { ok: false, latencyMs: 0, error: e instanceof Error ? e.message : String(e) }
        }
      }
    } finally {
      isTestingDraft = false
      isStoppingDraft = false
      draftActiveModel = null
      draftTestAbort = null
    }
  }

  // Stops the draft test in flight, from either modal: aborts the
  // in-flight probe fetch now, so Stop lands within one probe instead of
  // waiting out the backend's probe cap. Results probed so far are kept;
  // a fresh Test Models run clears them and starts over.
  function stopDraftModelTests() {
    if (!isTestingDraft) return
    isStoppingDraft = true
    draftTestAbort?.abort()
  }

  // Probes the models currently visible in the picker, top to bottom in
  // display order, skipping the ones already in the combo (shown blue, never
  // probed). Sequential by design: the order is the point — the operator
  // watches the active row walk down the list, instead of the active marker
  // jumping around in combo-member order. The picker passes its visible
  // values; the combo id is the saved row's when editing, 'draft' while
  // creating — the same call the old header button made.
  async function handleTestDraftModels(visibleValues: string[]) {
    if (modelPickerTarget !== 'combo' || isTestingDraft) return
    const targets = visibleValues.filter((v) => !modalModels.includes(v))
    await runDraftModelTests(targets)
  }

  // Probes the models already in the combo, from the Test Models button
  // restored to the edit modal header. No picker-target guard: the picker
  // may not even be open when this runs.
  async function handleTestComboModels() {
    await runDraftModelTests(modalModels)
  }

  // "Add active models": after a probe run, add the models that answered
  // alive to the draft. Models already in the combo stay — this only adds
  // the green ones, it never drops the existing members. This only rewrites
  // the local draft; nothing is saved until the combo's Save.
  function handleAddActiveModels(aliveValues: string[]) {
    if (modelPickerTarget !== 'combo') return
    modalModels = [...new Set([...modalModels, ...aliveValues])]
  }

  // "Remove inactive models": after a probe run, drop the models that
  // answered dead from the draft. The green ones stay, and so do any
  // members never probed. This only rewrites the local draft; nothing is
  // saved until the combo's Save.
  function handleRemoveInactiveModels() {
    const { models, results, removed } = removeDeadDraftModels(modalModels, draftTestResults)
    if (removed === 0) return
    modalModels = models
    draftTestResults = results
    notifications.success(`Removed ${removed} inactive model${removed === 1 ? '' : 's'} from the combo draft.`)
  }
  async function handleDeleteCombos() {
    if (!confirmState) return
    const ids = confirmState.ids
    let deleted = 0
    for (const id of ids) {
      try {
        await api.deleteCombo(id)
        deleted++
      } catch (e) {
        console.error(`Failed to delete combo ${id}:`, e)
      }
    }
    confirmState = null
    clearSelection()
    onRefresh()
    if (deleted < ids.length) {
      notifications.error(`Deleted ${deleted} of ${ids.length} combo(s). The rest could not be removed.`)
    }
  }

  function handleDeleteSelected() {
    if (selectedCombos.length === 0) return
    confirmState = {
      name: selectedCombos.map((c) => c.name).join(', '),
      ids: selectedCombos.map((c) => c.id),
    }
  }

  let bulkStrategy = $state('')

  // Upstream rewrote the whole comboStrategies map and then one combo row per
  // selected combo. The settings endpoint now merges per combo, so only the
  // changed entries travel and the combo rows are not touched at all: the
  // strategy never lived on them.
  async function handleApplyBulkStrategy() {
    if (!bulkStrategy || selectedCombos.length === 0) return
    const targets = selectedCombos
    let next = comboStrategies
    for (const combo of targets) {
      next = updateComboStrategy(next, combo.name, bulkStrategy)
    }
    try {
      await saveComboStrategies(next)
      bulkStrategy = ''
      onRefresh()
    } catch (e) {
      notifications.info(
        'Failed to set strategy: ' + (e instanceof Error ? e.message : String(e))
      )
    }
  }

</script>

<div class="flex min-w-0 flex-col gap-6 px-1 sm:px-0">
  <CombosHeader onCreateClick={openCreateModal} />
  <div class="flex flex-wrap items-center justify-end gap-2">
    <div class="relative w-full sm:w-64">
      <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted" />
      <input
        type="text"
        bind:value={searchQuery}
        placeholder={t('Search combos…')}
        aria-label={t('Search combos')}
        class="w-full rounded-[10px] border border-transparent bg-surface-2 py-2 pl-9 pr-9 text-sm text-text-main transition-all duration-150 ease-out placeholder-text-muted/70 focus:border-brand-500/40 focus:outline-none focus:ring-2 focus:ring-brand-500/30"
      />
      {#if searchQuery}
        <button
          type="button"
          onclick={() => (searchQuery = '')}
          aria-label={t('Clear search')}
          class="absolute right-2 top-1/2 -translate-y-1/2 rounded p-1 text-text-muted transition-colors hover:text-text-main"
        >
          <X class="h-4 w-4" />
        </button>
      {/if}
    </div>
    <Button onclick={handleReconcile} variant="ghost" size="sm" loading={isReconciling}>{t('Reconcile rules')}</Button>
    {#if reconcileNote}
      <span class="text-[11px] text-text-muted">{reconcileNote}</span>
    {/if}
  </div>

  <!-- Upstream selection bar: the count is on the checkbox, and the bulk
       actions only exist while something is selected, so the destructive
       Delete is never sitting next to Create. -->
  {#if llmCombos.length > 0}
    <div
      class="flex min-w-0 flex-col gap-2 rounded-lg border border-black/5 bg-black/[0.015] px-3 py-2 dark:border-white/5 dark:bg-white/[0.02] sm:flex-row sm:items-center sm:justify-between"
    >
      <label class="flex cursor-pointer items-center gap-2 text-xs text-text-muted hover:text-primary select-none">
        <input
          type="checkbox"
          checked={allSelected}
          onchange={toggleSelectAll}
          class="h-3.5 w-3.5 rounded border-gray-300 text-primary focus:ring-primary"
        />
        <span>
          {selectedCombos.length > 0 ? `${selectedCombos.length} selected` : `Select all (${filteredCombos.length})`}
        </span>
      </label>

      {#if selectedCombos.length > 0 || normalizedQuery}
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          {#if normalizedQuery}
            <span class="text-xs text-text-muted">
              {filteredCombos.length} of {llmCombos.length} shown
            </span>
          {/if}
          {#if selectedCombos.length > 0}
            <div class="w-full min-w-[160px] sm:w-[200px]">
              <select
                bind:value={bulkStrategy}
                class="w-full bg-surface-2 border border-border rounded-lg px-2.5 py-1.5 text-xs text-text-main focus:outline-none focus:ring-brand-500 focus:border-brand-500 cursor-pointer"
              >
                <option value="" disabled>{t('Set strategy…')}</option>
                {#each comboStrategyOptions(globalComboStrategy) as strategy (strategy.value)}
                  <option value={strategy.value}>{strategy.label}</option>
                {/each}
              </select>
            </div>
            <Button
              size="sm"
              variant="outline"
              onclick={handleApplyBulkStrategy}
              disabled={!bulkStrategy}
              class="whitespace-nowrap"
            >{t('Apply Strategy')}</Button>
            <Button
              icon="delete"
              size="sm"
              variant="danger"
              onclick={handleDeleteSelected}
              class="whitespace-nowrap"
            >
              Delete ({selectedCombos.length})
            </Button>
            <Button size="sm" variant="ghost" onclick={clearSelection} class="whitespace-nowrap">{t('Clear')}</Button>
          {/if}
        </div>
      {/if}
    </div>
  {/if}

  <!-- Model arena (N18b): one prompt against up to six combo members. -->
  <div class="mb-6 rounded-xl border border-border bg-surface">
    <button
      type="button"
      class="w-full flex items-center gap-2 px-4 py-3 text-left"
      onclick={() => (arenaResults = [])}
      aria-expanded={arenaResults.length > 0 || arenaRunning}
    >
      <span class="material-symbols-outlined text-[18px] text-brand-500">compare_arrows</span>
      <span class="text-sm font-bold">{t('Model arena')}</span>
      <span class="text-xs text-text-muted">{t('— run one prompt against several members side by side')}</span>
    </button>
    <div class="px-4 pb-4 space-y-3">
      <textarea
        rows={2}
        bind:value={arenaPrompt}
        placeholder={t('Ask every selected member the same thing…')}
        class="w-full rounded-lg border border-border bg-surface-2 px-3 py-2 text-sm text-text-main focus:outline-none focus:border-brand-500"
      ></textarea>
      {#if arenaCandidates.length === 0}
        <p class="text-xs text-text-muted">{t('Combo members appear here once a combo has models.')}</p>
      {:else}
        <div class="flex flex-wrap items-center gap-1.5">
          <Button
            variant="secondary"
            size="sm"
            onclick={() => {
              arenaSearch = ''
              showArenaPicker = true
            }}
          >
            {t('Add models')}
          </Button>
          {#if arenaMembers.length > 0}
            <span class="text-[11px] text-text-muted">{arenaMembers.length}/6 selected</span>
            {#each arenaMembers as member (member)}
              <span
                class="inline-flex items-center gap-1 rounded-full border border-brand-500 bg-brand-500/10 py-0.5 pr-1 pl-2.5 text-[11px] font-medium text-brand-500"
              >
                <span class="max-w-56 truncate">{member}</span>
                <button
                  type="button"
                  onclick={() => toggleArenaMember(member)}
                  aria-label={t('Remove') + ' ' + member}
                  title={t('Remove')}
                  class="flex h-3.5 w-3.5 cursor-pointer items-center justify-center rounded-full hover:bg-brand-500/20"
                >
                  <X class="h-3 w-3" />
                </button>
              </span>
            {/each}
          {/if}
        </div>
      {/if}
      <div class="flex items-center gap-2">
        <button
          type="button"
          onclick={runArena}
          disabled={arenaRunning || arenaMembers.length === 0}
          class="rounded-lg bg-brand-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-brand-500 disabled:opacity-50 transition-colors"
        >
          {arenaRunning ? 'Running…' : `Run on ${arenaMembers.length} member${arenaMembers.length === 1 ? '' : 's'}`}
        </button>
      </div>
      {#if arenaError}
        <p class="text-xs text-red-500" role="alert">{arenaError}</p>
      {/if}
      {#if arenaResults.length > 0}
        <div class="grid gap-3 md:grid-cols-2">
          {#each arenaResults as res (res.member)}
            <div class="rounded-lg border border-border bg-surface-2 p-3 space-y-1">
              <div class="flex items-center gap-2">
                <span class="text-xs font-bold text-text-main">{res.member}</span>
                {#if res.latencyMs}
                  <span class="text-[11px] text-text-muted">{res.latencyMs}ms</span>
                {/if}
                {#if res.tokens}
                  <span class="text-[11px] text-text-muted">{res.tokens} tok</span>
                {/if}
              </div>
              {#if res.skipped}
                <p class="text-[11px] text-amber-500">skipped — {res.skipped}</p>
              {:else if res.error}
                <p class="text-[11px] text-red-500">{res.error}</p>
              {:else}
                <p class="text-xs text-text-main whitespace-pre-wrap">{res.content}</p>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    </div>
  </div>

  <!-- Combos List -->
  {#if llmCombos.length === 0}
    <Card>
      <div class="text-center py-12">
        <div class="inline-flex items-center justify-center w-16 h-16 rounded-full bg-brand-500/10 text-brand-500 mb-4">
          <Layers class="w-8 h-8" />
        </div>
        <p class="text-text-main font-medium mb-1">{t('No combos yet')}</p>
        <p class="text-sm text-text-muted mb-4">{t('Create model combos with fallback support')}</p>
        <Button icon="add" onclick={openCreateModal} class="w-full sm:w-auto">{t('Create Combo')}</Button>
      </div>
    </Card>
  {:else}
    {#if filteredCombos.length === 0}
      <Card>
        <div class="text-center py-10">
          <p class="text-text-main font-medium mb-1">No combos match “{searchQuery.trim()}”</p>
          <p class="text-sm text-text-muted mb-4">
            Try a shorter query, or clear the search to see all {llmCombos.length} combos.
          </p>
          <Button variant="secondary" onclick={() => (searchQuery = '')}>{t('Clear search')}</Button>
        </div>
      </Card>
    {:else}
      <div class="flex flex-col gap-4">
        {#each filteredCombos as combo (combo.id)}
          <ComboCard
            {combo}
            strategyInfo={comboStrategies[combo.name]}
            globalStrategy={globalComboStrategy}
            {copiedId}
            onSetStrategy={handleSetStrategy}
            onSetResponseTimeout={handleSetResponseTimeout}
            onToggleStoredOrder={handleToggleStoredOrder}
            onOpenJudgePicker={(c) => { editingCombo = c; openModelPicker('judge') }}
            onClearJudge={clearJudge}
            onOpenRouterPicker={(c) => { editingCombo = c; openModelPicker('router') }}
            onOpenPolicyModal={(c) => (policyCombo = c)}
            onCopy={copyName}
            onEdit={openEditModal}
            onDelete={(c) => (confirmState = { name: c.name, ids: [c.id] })}
            onTest={handleTestCombo}
            isTesting={!!testingCombos[combo.id]}
            testData={comboTestResults[combo.id]}
            isSelected={selectedIds.has(combo.id)}
            onToggleSelect={toggleSelect}
          />
        {/each}
      </div>
    {/if}
  {/if}

  <!-- Vision / Audio Adapter Section -->
  <CapacityAdapterSection
    {capacityAdapter}
    onSaveAdapter={saveCapacityAdapter}
    onOpenModelPicker={openModelPicker}
  />
</div>

<!-- Create / Edit Combo Modal (key forces remount = upstream remount reset) -->
{#key editingCombo?.id || modalNameResetKey}
  <CreateComboModal
    isOpen={isCreatingOpen}
    {editingCombo}
    models={modalModels}
    isSaving={isSavingCombo}
    saveError={comboSaveError}
    responseTimeoutMs={editingCombo ? comboStrategies[editingCombo.name]?.firstTokenTimeoutMs ?? 0 : 0}
    responseGraceMs={editingCombo ? comboStrategies[editingCombo.name]?.firstTokenGraceMs : undefined}
    budgetLimitUsd={editingCombo?.budgetLimitMicros ? editingCombo.budgetLimitMicros / 1_000_000 : undefined}
    budgetPeriodSeed={editingCombo?.budgetPeriod || 'monthly'}
    onClose={closeModal}
    onSave={handleSaveCombo}
    onOpenModelPicker={() => openModelPicker('combo')}
    onTestModels={handleTestComboModels}
    onStopTestModels={stopDraftModelTests}
    onRemoveInactiveModels={handleRemoveInactiveModels}
    onUpdateModels={(newModels) => (modalModels = newModels)}
    draftTestResults={draftTestResults}
    isTestingDraft={isTestingDraft}
    isStoppingDraft={isStoppingDraft}
    draftActiveModel={draftActiveModel}
  />
{/key}

<!-- Model Picker Modal -->
<ModelPickerModal
  isOpen={showModelPicker}
  target={modelPickerTarget}
  {connectionSummary}
  combos={llmCombos}
  {providerNodes}
  currentComboName={editingCombo?.name}
  {addedModelValues}
  onSelect={handleSelectModel}
  onDeselect={handleDeselectModel}
  onSelectAll={handleSelectAllModels}
  onDeselectAll={handleDeselectAllModels}
  testResults={draftTestResults}
  isTesting={isTestingDraft}
  isStoppingTest={isStoppingDraft}
  activeTestModel={draftActiveModel}
  onTestModels={handleTestDraftModels}
  onStopTestModels={stopDraftModelTests}
  onAddActiveModels={handleAddActiveModels}
  onClose={() => (showModelPicker = false)}
/>

<!-- Smart Router policy editor (upstream SmartPolicyModal parity) -->
<SmartPolicyModal
  isOpen={!!policyCombo}
  onClose={() => (policyCombo = null)}
  comboName={policyCombo?.name || ''}
  currentPolicy={policyCombo ? comboStrategies[policyCombo.name]?.smartPolicy : undefined}
  currentThreshold={policyCombo ? comboStrategies[policyCombo.name]?.confidenceThreshold : undefined}
  currentRouterModel={policyCombo ? comboStrategies[policyCombo.name]?.routerModel : undefined}
  suggestedModels={policyComboModels}
  onSave={(cfg) => policyCombo && handleSaveSmartPolicy(policyCombo.name, cfg)}
/>

<!-- Confirm Delete Modal (upstream ConfirmModal parity) -->
<ConfirmModal
  isOpen={!!confirmState}
  title={t('Delete Combo')}
  message={
    confirmState
      ? confirmState.ids.length === 1
        ? `Delete combo "${confirmState.name}"?`
        : `Delete ${confirmState.ids.length} combo(s)? (${confirmState.name})`
      : 'Delete this combo?'
  }
  onClose={() => (confirmState = null)}
  onConfirm={handleDeleteCombos}
/>

<!-- Arena member picker: one popup behind a single button, instead of the
  inline pill list that grew too tall with many combos. -->
{#if showArenaPicker}
  <div class="fixed inset-0 z-[70] flex items-center justify-center p-4">
    <div
      class="absolute inset-0 bg-black/50 backdrop-blur-[2px] fade-in"
      onclick={() => (showArenaPicker = false)}
      aria-hidden="true"
    ></div>
    <div
      class="relative z-10 flex max-h-[85vh] w-full max-w-md flex-col overflow-hidden rounded-[14px] border border-border-subtle bg-surface p-4 shadow-[var(--shadow-elev)] fade-in"
      role="dialog"
      aria-modal="true"
      aria-label={t('Select arena members')}
    >
      <div class="mb-3 flex items-center justify-between">
        <h3 class="text-sm font-bold">{t('Select arena members')}</h3>
        <button
          type="button"
          onclick={() => (showArenaPicker = false)}
          aria-label={t('Close')}
          title={t('Close')}
          class="flex h-7 w-7 cursor-pointer items-center justify-center rounded-lg text-text-muted hover:bg-black/5 hover:text-text-main dark:hover:bg-white/5"
        >
          <X class="h-4 w-4" />
        </button>
      </div>
      <div class="relative mb-2">
        <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-text-muted" />
        <input
          type="text"
          bind:value={arenaSearch}
          placeholder={t('Search models…')}
          aria-label={t('Search models')}
          class="w-full rounded-[10px] border border-transparent bg-surface-2 py-2 pr-3 pl-9 text-sm text-text-main transition-all duration-150 ease-out placeholder-text-muted/70 focus:border-brand-500/40 focus:outline-none focus:ring-2 focus:ring-brand-500/30"
        />
      </div>
      <p class="mb-2 text-[11px] text-text-muted">{arenaMembers.length}/6 selected</p>
      <div class="min-h-0 flex-1 space-y-1 overflow-y-auto">
        {#each filteredArenaCandidates as candidate (candidate)}
          <button
            type="button"
            onclick={() => toggleArenaMember(candidate)}
            class="flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-3 py-2 text-left text-xs font-medium transition-colors {arenaMembers.includes(candidate)
              ? 'border-brand-500 bg-brand-500/10 text-brand-500'
              : 'border-border text-text-muted hover:text-text-main'}"
          >
            <span class="min-w-0 flex-1 truncate">{candidate}</span>
            {#if arenaMembers.includes(candidate)}
              <Check class="h-4 w-4 shrink-0" />
            {/if}
          </button>
        {:else}
          <p class="py-2 text-xs text-text-muted">{t('No models match your filter.')}</p>
        {/each}
      </div>
      <div class="mt-3 flex justify-end">
        <Button onclick={() => (showArenaPicker = false)}>{t('Done')}</Button>
      </div>
    </div>
  </div>
{/if}
