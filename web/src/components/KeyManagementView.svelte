<!-- 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { Loader2 } from 'lucide-svelte'
  import { api, type APIKey } from '../api/client'
  import { notifications } from '../lib/notifications'
  import { t } from '../lib/i18n.svelte'
  import Modal from '../lib/ui/Modal.svelte'
  import ApiKeysTable from './keys/ApiKeysTable.svelte'
  import CreatedApiKeysDialog from './keys/CreatedApiKeysDialog.svelte'
  import {
    duplicateBatchKeyNames,
    fillBatchKeyNames,
    planBulkKeys,
    type BulkKeyProblem,
  } from '../lib/bulk-keys'

  interface Props {
    apiKeys?: APIKey[]
    onRefresh?: () => void
    refreshRevision?: number
  }

  let { apiKeys = [], onRefresh, refreshRevision = 0 }: Props = $props()
  let localRefreshVersion = $state(0)
  const pageRefreshVersion = $derived(refreshRevision + localRefreshVersion)
  let validatedNames = $state<string[]>([])

  function refreshKeys() {
    localRefreshVersion += 1
    onRefresh?.()
  }

  // The existing table owns rename, policies, reset, rotation and deletion.
  // Only creation and its one-time secrets belong to this view.
  let isCreateKeyOpen = $state(false)
  let createKeyTab = $state<'single' | 'bulk'>('single')
  let newKeyName = $state('')
  let isSubmittingKey = $state(false)
  let newlyCreatedKey = $state<string | null>(null)
  let bulkKeyText = $state('')
  let bulkKeyBusy = $state(false)
  let bulkKeyError = $state<string | null>(null)
  let bulkKeyResults = $state<{ name: string; machineId: string; key: string }[]>([])
  const isBusy = $derived(isSubmittingKey || bulkKeyBusy)

  async function handleCreateKey(e: SubmitEvent) {
    e.preventDefault()
    if (isBusy || bulkKeyResults.length > 0 || newlyCreatedKey || !newKeyName.trim()) return

    isSubmittingKey = true
    try {
      const res = await api.createApiKey({ name: newKeyName.trim() })
      if (res.key) {
        newlyCreatedKey = res.key
        localStorage.setItem('zrouterx_key', res.key)
        newKeyName = ''
        isCreateKeyOpen = false
        refreshKeys()
      }
    } catch (err) {
      notifications.error(`Failed to create key: ${err instanceof Error ? err.message : String(err)}`)
    } finally {
      isSubmittingKey = false
    }
  }

  // Plan on each edit; creation still uses the existing single-key endpoint,
  // sequentially, so bulk issuance needs no new API or concurrent write path.
  const bulkPlan = $derived(planBulkKeys(bulkKeyText))
  const bulkEntries = $derived(fillBatchKeyNames(bulkPlan.entries))
  const bulkProblems = $derived.by(() => {
    const parse: BulkKeyProblem[] = bulkPlan.problems.map((p) => ({ ...p, reason: `line ${p.line}: ${p.reason}` }))
    const dupes = duplicateBatchKeyNames(bulkEntries, [...apiKeys.map((k) => k.name || ''), ...validatedNames])
    return [...parse, ...dupes]
  })

  function resetBulkKeyForm() {
    bulkKeyText = ''
    bulkKeyError = null
    bulkKeyResults = []
    validatedNames = []
  }

  // All dismissal paths share the same guard: an in-flight response must never
  // be discarded before the operator has a chance to save its one-time secret.
  function closeCreateKeyModal() {
    if (isBusy || bulkKeyResults.length > 0 || newlyCreatedKey) return
    isCreateKeyOpen = false
    newKeyName = ''
    createKeyTab = 'single'
    resetBulkKeyForm()
  }

  function closeCreatedKeys() {
    if (isBusy) return
    newlyCreatedKey = null
    resetBulkKeyForm()
    isCreateKeyOpen = false
    newKeyName = ''
    createKeyTab = 'single'
  }

  async function handleBulkCreateKeys() {
    if (isBusy || bulkKeyResults.length > 0 || newlyCreatedKey || bulkEntries.length === 0 || bulkProblems.length > 0) return
    const entries = bulkEntries
    bulkKeyBusy = true
    bulkKeyError = null
    const created: { name: string; machineId: string; key: string }[] = []
    try {
      // Inventory validation is an explicit create action, never a mount-time
      // fetch. The shell intentionally does not preload the full key list.
      const existing = await api.getApiKeys()
      validatedNames = existing.map((key) => key.name || '')
      if (duplicateBatchKeyNames(entries, validatedNames).length > 0) return
      for (const entry of entries) {
        const res = await api.createApiKey({ name: entry.name, machineId: entry.machineId })
        if (!res.key) throw new Error(`no secret returned for "${entry.name}"`)
        created.push({ name: entry.name, machineId: entry.machineId, key: res.key })
      }
      bulkKeyResults = created
      // Preserve the existing session/storage contract; only the download's
      // display name changes with the ZeroRoute UI branding.
      localStorage.setItem('zrouterx_key', created[created.length - 1].key)
      bulkKeyText = ''
    } catch (err) {
      // Partial batches are real results: retain every minted secret and show
      // the failure alongside the download, not behind the result dialog.
      bulkKeyResults = created
      bulkKeyError = `Created ${created.length} of ${entries.length}: ${err instanceof Error ? err.message : String(err)}`
    } finally {
      bulkKeyBusy = false
      if (created.length > 0) refreshKeys()
    }
  }
</script>

<div class="flex flex-col gap-6">
  <header class="space-y-1">
    <h1 class="text-xl font-semibold text-text-main">{t('Key Management')}</h1>
    <p class="text-sm text-text-muted">{t('Manage gateway access keys for ZeroRoute clients. Provider credentials are managed in Providers.')}</p>
  </header>
  <ApiKeysTable refreshVersion={pageRefreshVersion} onRefresh={onRefresh} onCreate={() => (isCreateKeyOpen = true)} />
</div>

<Modal
  isOpen={isCreateKeyOpen && bulkKeyResults.length === 0 && !newlyCreatedKey}
  onClose={closeCreateKeyModal}
  title={t('Create API Key')}
  size={createKeyTab === 'bulk' ? 'lg' : 'md'}
>
  <div class="space-y-4">
    <div class="flex gap-1 rounded-lg border border-border bg-surface-2/50 p-1">
      <button
        type="button"
        disabled={isBusy}
        onclick={() => (createKeyTab = 'single')}
        class="flex-1 rounded-md px-3 py-1.5 text-xs font-semibold transition cursor-pointer {createKeyTab === 'single'
          ? 'bg-surface text-text-main shadow-sm'
          : 'text-text-muted hover:text-text-main'}"
      >{t('Single')}</button>
      <button
        type="button"
        disabled={isBusy}
        onclick={() => (createKeyTab = 'bulk')}
        class="flex-1 rounded-md px-3 py-1.5 text-xs font-semibold transition cursor-pointer {createKeyTab === 'bulk'
          ? 'bg-surface text-text-main shadow-sm'
          : 'text-text-muted hover:text-text-main'}"
      >{t('Bulk')}</button>
    </div>
    {#if createKeyTab === 'single'}
      <form onsubmit={handleCreateKey} class="space-y-4">
        <div class="space-y-1">
          <label for="key-name-input" class="block text-xs font-semibold text-text-muted">{t('Key Name')}</label>
          <input
            id="key-name-input"
            type="text"
            bind:value={newKeyName}
            disabled={isBusy}
            placeholder={t('Production Key')}
            class="w-full px-3 py-2 rounded-lg bg-bg border border-border text-sm text-text-main focus:outline-none focus:border-brand-500"
          />
        </div>
        <div class="flex gap-2 pt-2">
          <button
            type="submit"
            disabled={!newKeyName.trim() || isBusy}
            class="flex-1 py-2 px-4 rounded-lg bg-brand-500 hover:bg-brand-600 disabled:opacity-50 text-white font-semibold text-xs transition cursor-pointer flex items-center justify-center gap-1.5"
          >
            {#if isSubmittingKey}
              <Loader2 class="w-3.5 h-3.5 animate-spin" />
              <span>{t('Creating...')}</span>
            {:else}
              <span>{t('Create')}</span>
            {/if}
          </button>
          <button
            type="button"
            disabled={isBusy}
            onclick={closeCreateKeyModal}
            class="flex-1 py-2 px-4 rounded-lg bg-surface-2 hover:bg-surface-3 text-text-main font-semibold text-xs transition cursor-pointer border border-border"
          >{t('Cancel')}</button>
        </div>
      </form>
    {:else}
      <!-- One line per key, "name | machineId", both halves optional. -->
      <div class="space-y-3">
        <div class="space-y-1">
          <label for="bulk-keys-input" class="block text-xs font-semibold text-text-muted">{t('One key per line —')}<span class="font-code">{t('name | machineId')}</span></label>
          <textarea
            id="bulk-keys-input"
            bind:value={bulkKeyText}
            disabled={isBusy}
            rows={7}
            placeholder={'office | m-abc-123\nlaptop\n| m-def-456'}
            class="w-full px-3 py-2 rounded-lg bg-bg border border-border text-xs font-mono text-text-main placeholder:text-text-subtle focus:outline-none focus:border-brand-500 resize-y"
          />
          <p class="text-[11px] text-text-subtle">{t('Both halves are optional. A blank name becomes')}<span class="font-code">{t('Key N')}</span>.</p>
        </div>
        {#if bulkEntries.length > 0 || bulkProblems.length > 0}
          <div class="rounded-lg border border-border bg-surface-2/50 px-3 py-2 space-y-1">
            <p class="text-xs font-semibold text-text-main">{bulkEntries.length} key{bulkEntries.length === 1 ? '' : 's'} will be created</p>
            {#each bulkEntries.slice(0, 8) as entry, index (index)}
              <p class="text-[11px] font-mono text-text-muted truncate">{entry.name || '(unnamed)'}{entry.machineId ? ` · ${entry.machineId}` : ''}</p>
            {/each}
            {#if bulkEntries.length > 8}
              <p class="text-[11px] text-text-subtle">+{bulkEntries.length - 8} more</p>
            {/if}
          </div>
        {/if}
        {#if bulkProblems.length > 0}
          <div class="rounded-lg border border-error/30 bg-error/10 px-3 py-2 space-y-1">
            <p class="text-xs font-semibold text-error">{bulkProblems.length} problem{bulkProblems.length === 1 ? '' : 's'} to fix first</p>
            {#each bulkProblems.slice(0, 6) as problem (problem.line + problem.reason)}
              <p class="text-[11px] text-error/90">{problem.reason}</p>
            {/each}
          </div>
        {/if}
        {#if bulkKeyError}
          <div class="rounded-lg border border-warning/30 bg-warning/10 px-3 py-2">
            <p class="text-xs font-semibold text-warning">{bulkKeyError}</p>
          </div>
        {/if}
        <div class="flex gap-2 pt-1">
          <button
            type="button"
            disabled={bulkEntries.length === 0 || bulkProblems.length > 0 || isBusy}
            onclick={handleBulkCreateKeys}
            aria-label={t('Create keys')}
            class="flex-1 py-2 px-4 rounded-lg bg-brand-500 hover:bg-brand-600 disabled:opacity-50 text-white font-semibold text-xs transition cursor-pointer flex items-center justify-center gap-1.5"
          >
            {#if bulkKeyBusy}
              <Loader2 class="w-3.5 h-3.5 animate-spin" />
              <span>{t('Creating…')}</span>
            {:else}
              <span>Create {bulkEntries.length || ''}</span>
            {/if}
          </button>
          <button
            type="button"
            disabled={isBusy}
            onclick={closeCreateKeyModal}
            class="flex-1 py-2 px-4 rounded-lg bg-surface-2 hover:bg-surface-3 text-text-main font-semibold text-xs transition cursor-pointer border border-border"
          >{t('Cancel')}</button>
        </div>
      </div>
    {/if}
  </div>
</Modal>

<CreatedApiKeysDialog
  keyValue={newlyCreatedKey}
  results={bulkKeyResults}
  error={bulkKeyError}
  busy={isBusy}
  onClose={closeCreatedKeys}
/>
