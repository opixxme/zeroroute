<!-- 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { t } from '../../lib/i18n.svelte'
  import { notifications } from '../../lib/notifications'
  import {
    api,
    type AccountTestResult,
    type AccountTestStatus,
    type AccountTestSummary,
    type ProviderConnection
  } from '../../api/client'
  import { emailPrivacy, formatEmailLabel } from '../../lib/privacy'

  interface Props {
    isOpen: boolean
    providerId: string
    providerName: string
    /** Model ids loaded for this provider (registry + synced + custom). Empty
     * means the provider carries no loaded model, so the operator types one. */
    models: string[]
    connections: ProviderConnection[]
    onClose: () => void
    onRefresh: () => void
  }

  let { isOpen, providerId, providerName, models, connections, onClose, onRefresh }: Props = $props()

  type Phase = 'setup' | 'running' | 'done'

  let phase = $state<Phase>('setup')
  let selectedModel = $state('')
  let customModel = $state('')
  let results = $state<AccountTestResult[]>([])
  let summary = $state<AccountTestSummary | null>(null)
  let selectedIds = $state<Set<string>>(new Set())
  let abort: AbortController | null = null
  let isDeleting = $state(false)
  let deleteDone = $state(0)
  let deleteFailed = $state(0)

  // Only active connections are dialed; the sweep skips disabled rows the
  // same way the one-by-one probe does.
  let activeConnections = $derived(connections.filter((c) => c.isActive === 1))
  let modelToTest = $derived(models.length > 0 ? selectedModel || models[0] || '' : customModel.trim())
  // Problem rows are everything that did not answer: empty, invalid,
  // rate-limited, timed out, or errored. Skipped and credential-less rows
  // are non-results, not failures, so they carry no checkbox.
  let problemResults = $derived(
    results.filter((r) => r.status !== 'ok' && r.status !== 'skipped' && r.status !== 'no_credential')
  )
  let canStart = $derived(modelToTest !== '' && activeConnections.length > 0)

  // Fresh state on every open: a re-opened modal must not show the previous
  // sweep's rows, and a model list that loaded after mount still needs its
  // default selected.
  $effect(() => {
    if (isOpen) {
      phase = 'setup'
      results = []
      summary = null
      selectedIds = new Set()
      isDeleting = false
      deleteDone = 0
      deleteFailed = 0
      if (models.length > 0 && !models.includes(selectedModel)) {
        selectedModel = models[0]
      }
    }
  })

  function statusLabel(status: AccountTestStatus): string {
    switch (status) {
      case 'ok':
        return t('OK')
      case 'empty':
        return t('Empty')
      case 'key_invalid':
        return t('Invalid key')
      case 'rate_limited':
        return t('Rate limited')
      case 'timeout':
        return t('Timeout')
      case 'error':
        return t('Error')
      case 'no_credential':
        return t('No credential')
      case 'skipped':
        return t('Skipped')
    }
  }

  function statusBadgeClass(status: AccountTestStatus): string {
    switch (status) {
      case 'ok':
        return 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/30'
      case 'empty':
        return 'bg-red-500/10 text-red-600 dark:text-red-400 border-red-500/30'
      case 'key_invalid':
      case 'rate_limited':
      case 'timeout':
      case 'error':
        return 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border-amber-500/30'
      case 'no_credential':
      case 'skipped':
        return 'bg-surface-2 text-text-muted border-border'
    }
  }

  function toggleRow(id: string) {
    const next = new Set(selectedIds)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    selectedIds = next
  }

  function toggleAllProblems() {
    if (selectedIds.size === problemResults.length) {
      selectedIds = new Set()
    } else {
      selectedIds = new Set(problemResults.map((r) => r.id))
    }
  }

  async function startTest() {
    if (!canStart || phase === 'running') return
    phase = 'running'
    results = []
    summary = null
    selectedIds = new Set()
    abort = new AbortController()
    try {
      const out = await api.testAccounts(
        providerId,
        modelToTest,
        (r) => {
          results = [...results, r]
          // Empty accounts are the ones this sweep exists to find, so they
          // start checked for deletion; anything else the operator picks.
          if (r.status === 'empty') {
            selectedIds = new Set([...selectedIds, r.id])
          }
        },
        abort.signal
      )
      summary = out.summary
      phase = 'done'
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') {
        // Stopped mid-sweep: the rows already streamed stay on screen as
        // the partial result instead of vanishing with the error.
        phase = 'done'
      } else {
        notifications.error(t('Test accounts failed') + `: ${err instanceof Error ? err.message : String(err)}`)
        phase = 'setup'
      }
    } finally {
      abort = null
    }
  }

  function stopTest() {
    abort?.abort()
  }

  function close() {
    if (phase === 'running') stopTest()
    if (isDeleting) return
    onClose()
  }

  async function deleteSelected() {
    const targets = problemResults.filter((r) => selectedIds.has(r.id))
    if (targets.length === 0 || isDeleting) return
    if (!confirm(t('Delete') + ` ${targets.length} ` + t('selected connection(s)? This cannot be undone.'))) return
    isDeleting = true
    deleteDone = 0
    deleteFailed = 0
    for (const r of targets) {
      try {
        await api.deleteConnection(r.id)
        deleteDone++
      } catch (e) {
        console.error('Error deleting connection:', e)
        deleteFailed++
      }
    }
    isDeleting = false
    selectedIds = new Set()
    onRefresh()
    if (deleteFailed > 0) {
      notifications.error(t('Deleted with') + ` ${deleteFailed} ` + t('failed request(s).'))
    } else {
      notifications.success(t('Deleted') + ` ${deleteDone} ` + t('connection(s).'))
    }
    onClose()
  }
</script>

{#if isOpen}
  <div class="fixed inset-0 z-50 flex items-center justify-center p-4">
    <div
      class="absolute inset-0 bg-black/50 backdrop-blur-[2px] fade-in"
      onclick={close}
      role="presentation"
    ></div>
    <div class="relative flex max-h-[85vh] w-full flex-col bg-surface border border-border-subtle rounded-[14px] shadow-[var(--shadow-elev)] fade-in max-w-2xl">
      <div class="flex shrink-0 items-center justify-between px-6 pt-5 pb-3 border-b border-border-subtle">
        <h2 class="text-lg font-semibold text-text-main">
          {t('Test Accounts')} — {providerName}
        </h2>
        <button
          type="button"
          onclick={close}
          disabled={isDeleting}
          aria-label={t('Close')}
          class="p-1 rounded text-text-muted hover:text-text-main disabled:opacity-40 disabled:cursor-not-allowed cursor-pointer"
        >
          <span class="material-symbols-outlined text-lg">close</span>
        </button>
      </div>

      <div class="min-h-0 flex-1 space-y-4 overflow-y-auto custom-scrollbar px-6 py-4">
        {#if phase === 'setup'}
          <p class="text-xs text-text-muted">
            {t('Each active account answers one tiny request with the model below, so dead keys and empty balances show up here instead of passing the connection probe.')}
          </p>
          {#if activeConnections.length === 0}
            <p class="text-xs text-text-main">{t('No active connections to test.')}</p>
          {:else}
            <div class="flex flex-col gap-1.5">
              <label for="test-accounts-model" class="text-sm font-medium text-text-main">{t('Model')}</label>
              {#if models.length > 0}
                <select
                  id="test-accounts-model"
                  bind:value={selectedModel}
                  class="w-full bg-surface-2 border border-border rounded-lg px-3 py-2 text-sm text-text-main focus:outline-none focus:border-primary cursor-pointer"
                >
                  {#each models as m (m)}
                    <option value={m}>{m}</option>
                  {/each}
                </select>
              {:else}
                <input
                  id="test-accounts-model"
                  type="text"
                  bind:value={customModel}
                  placeholder="zai-org/GLM-5.3-Flash"
                  class="w-full bg-surface-2 border border-border rounded-lg px-3 py-2 text-sm text-text-main placeholder:text-text-muted focus:outline-none focus:border-primary"
                />
                <p class="text-[11px] text-text-muted">
                  {t('This provider has no loaded model list — type the model id the accounts should answer with.')}
                </p>
              {/if}
            </div>
            <p class="text-xs text-text-muted">
              {t('The test sends a 1-token request — it barely uses any quota.')} ({activeConnections.length}
              {t('active accounts')})
            </p>
          {/if}
        {:else}
          <p class="text-xs text-text-muted" aria-live="polite">
            {#if phase === 'running'}
              {t('Testing')} {results.length} / {activeConnections.length}…
            {:else if summary}
              {t('OK')} {summary.ok} · {t('Empty')} {summary.empty} · {t('Invalid key')} {summary.invalid} ·
              {t('Rate limited')} {summary.rateLimited} · {t('Timeout')} {summary.timeout} · {t('Error')} {summary.error}
              {#if summary.noCredential > 0}· {t('No credential')} {summary.noCredential}{/if}
              {#if summary.skipped > 0}· {t('Skipped')} {summary.skipped}{/if}
            {/if}
          </p>

          {#if results.length === 0}
            <p class="py-6 text-center text-xs text-text-muted">
              {phase === 'running' ? t('Waiting for the first account…') : t('No accounts were tested.')}
            </p>
          {:else}
            <div class="overflow-x-auto rounded-lg border border-border-subtle">
              <table class="w-full text-left text-xs">
                <thead>
                  <tr class="border-b border-border-subtle bg-surface-2 text-text-muted">
                    {#if phase === 'done' && problemResults.length > 0}
                      <th class="px-3 py-2 w-8">
                        <input
                          type="checkbox"
                          checked={selectedIds.size === problemResults.length && problemResults.length > 0}
                          onchange={toggleAllProblems}
                          aria-label={t('Select all problem accounts')}
                          class="cursor-pointer accent-red-500"
                        />
                      </th>
                    {/if}
                    <th class="px-3 py-2 font-medium">{t('Account')}</th>
                    <th class="px-3 py-2 font-medium">{t('Status')}</th>
                    <th class="px-3 py-2 font-medium">{t('Message')}</th>
                    <th class="px-3 py-2 font-medium text-right">{t('Latency')}</th>
                  </tr>
                </thead>
                <tbody>
                  {#each results as r (r.id)}
                    {@const isProblem =
                      r.status !== 'ok' && r.status !== 'skipped' && r.status !== 'no_credential'}
                    <tr class="border-b border-border-subtle last:border-b-0">
                      {#if phase === 'done' && problemResults.length > 0}
                        <td class="px-3 py-2">
                          {#if isProblem}
                            <input
                              type="checkbox"
                              checked={selectedIds.has(r.id)}
                              onchange={() => toggleRow(r.id)}
                              aria-label={t('Select account') + ' ' + formatEmailLabel(r.name || r.id, $emailPrivacy)}
                              class="cursor-pointer accent-red-500"
                            />
                          {/if}
                        </td>
                      {/if}
                      <td class="px-3 py-2 text-text-main truncate max-w-[160px]">
                        {formatEmailLabel(r.name || r.id, $emailPrivacy)}
                      </td>
                      <td class="px-3 py-2">
                        <span
                          class="inline-flex items-center rounded-full border px-2 py-0.5 text-[11px] font-medium {statusBadgeClass(r.status)}"
                        >
                          {statusLabel(r.status)}
                        </span>
                      </td>
                      <td class="px-3 py-2 text-text-muted break-words max-w-[280px]">{r.message || '—'}</td>
                      <td class="px-3 py-2 text-right text-text-muted">
                        {r.latencyMs != null ? `${r.latencyMs} ms` : '—'}
                      </td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}

          {#if isDeleting}
            <p class="text-xs text-text-muted" aria-live="polite">
              {t('Deleting')} {deleteDone} / {selectedIds.size}…
            </p>
          {/if}
        {/if}
      </div>

      <div class="flex shrink-0 items-center justify-end gap-3 px-6 py-4 border-t border-border-subtle">
        {#if phase === 'setup'}
          <button
            type="button"
            onclick={close}
            class="px-3 py-1.5 text-xs font-semibold rounded-[8px] bg-surface-2 hover:bg-surface-3 text-text-main border border-border cursor-pointer"
          >
            {t('Cancel')}
          </button>
          <button
            type="button"
            onclick={startTest}
            disabled={!canStart}
            class="px-3 py-1.5 text-xs font-semibold rounded-[8px] bg-primary hover:bg-primary-hover text-white border border-primary cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
          >
            {t('Start Test')}
          </button>
        {:else if phase === 'running'}
          <button
            type="button"
            onclick={stopTest}
            class="px-3 py-1.5 text-xs font-semibold rounded-[8px] bg-surface-2 hover:bg-surface-3 text-text-main border border-border cursor-pointer"
          >
            {t('Stop')}
          </button>
        {:else}
          <button
            type="button"
            onclick={close}
            disabled={isDeleting}
            class="px-3 py-1.5 text-xs font-semibold rounded-[8px] bg-surface-2 hover:bg-surface-3 text-text-main border border-border cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
          >
            {t('Close')}
          </button>
          {#if problemResults.length > 0}
            <button
              type="button"
              onclick={deleteSelected}
              disabled={selectedIds.size === 0 || isDeleting}
              class="px-3 py-1.5 text-xs font-semibold rounded-[8px] bg-red-500/10 hover:bg-red-500/20 text-red-600 dark:text-red-400 border border-red-500/30 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {t('Delete Selected')} ({selectedIds.size})
            </button>
          {/if}
        {/if}
      </div>
    </div>
  </div>
{/if}
