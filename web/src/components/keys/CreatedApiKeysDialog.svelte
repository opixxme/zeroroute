<!-- 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { Check, CloudUpload, Copy } from 'lucide-svelte'
  import { copyToClipboard } from '../../lib/clipboard'
  import { formatKeyDownload } from '../../lib/bulk-keys'
  import { t } from '../../lib/i18n.svelte'
  import Modal from '../../lib/ui/Modal.svelte'

  interface Props {
    keyValue?: string | null
    results?: { name: string; machineId: string; key: string }[]
    error?: string | null
    busy?: boolean
    onClose: () => void
  }

  let { keyValue = null, results = [], error = null, busy = false, onClose }: Props = $props()
  let copiedId = $state<string | null>(null)
  const isBulk = $derived(results.length > 0)

  function close() {
    if (!busy) onClose()
  }

  function copy(text: string, id: string) {
    copyToClipboard(text)
    copiedId = id
    setTimeout(() => {
      if (copiedId === id) copiedId = null
    }, 2000)
  }

  function downloadBulkKeys() {
    const text = formatKeyDownload(results)
    const blob = new Blob([text], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'zeroroute-api-keys.txt'
    a.click()
    URL.revokeObjectURL(url)
  }
</script>

<Modal
  isOpen={isBulk || !!keyValue}
  onClose={close}
  title={isBulk ? `${results.length} API Key${results.length === 1 ? '' : 's'} Created` : t('API Key Created')}
  size={isBulk ? 'lg' : 'md'}
>
  <div class="space-y-4">
    <div class="bg-amber-500/10 border border-amber-500/20 rounded-xl p-4 space-y-1 text-amber-700 dark:text-amber-300">
      <p class="text-sm font-bold">{isBulk ? t('Save these keys now!') : t('Save this key now!')}</p>
      <p class="text-xs leading-relaxed">
        {#if isBulk}
          {t('This is the only time the secrets are shown — each row keeps a hash, not the key, so the table below cannot show it again. Treat the file you download as a credential.')}
        {:else}
          {t('This is the only time it is shown: the row keeps a hash, so the table below can show the mask but never the key again. If you lose it, rotate the key for a new one.')}
        {/if}
      </p>
    </div>

    {#if isBulk}
      {#if error}
        <div class="rounded-lg border border-warning/30 bg-warning/10 px-3 py-2" role="alert">
          <p class="text-xs font-semibold text-warning">{error}</p>
        </div>
      {/if}
      <div class="max-h-64 overflow-y-auto rounded-lg border border-border bg-bg divide-y divide-border">
        {#each results as result (result.key)}
          <div class="px-3 py-2 space-y-0.5">
            <p class="text-xs font-semibold text-text-main">{result.name}{result.machineId ? ` · ${result.machineId}` : ''}</p>
            <div class="flex items-center gap-2">
              <code class="flex-1 font-mono text-[11px] text-text-main truncate">{result.key}</code>
              <button
                type="button"
                onclick={() => copy(result.key, `bulk_${result.key}`)}
                class="shrink-0 text-text-muted hover:text-text-main cursor-pointer"
                aria-label={`Copy key for ${result.name}`}
              >
                {#if copiedId === `bulk_${result.key}`}
                  <Check class="w-3.5 h-3.5 text-success" />
                {:else}
                  <Copy class="w-3.5 h-3.5" />
                {/if}
              </button>
            </div>
          </div>
        {/each}
      </div>
      <div class="flex gap-2 pt-1">
        <button
          type="button"
          onclick={downloadBulkKeys}
          class="flex-1 py-2 px-4 rounded-lg bg-brand-500 hover:bg-brand-600 text-white font-semibold text-xs transition cursor-pointer flex items-center justify-center gap-1.5"
        >
          <CloudUpload class="w-3.5 h-3.5" />
          <span>{t('Download .txt')}</span>
        </button>
        <button
          type="button"
          disabled={busy}
          onclick={close}
          class="flex-1 py-2 px-4 rounded-lg bg-surface-2 hover:bg-surface-3 text-text-main font-semibold text-xs transition cursor-pointer border border-border"
        >{t('Done')}</button>
      </div>
    {:else}
      <div class="flex items-center gap-2">
        <input
          type="text"
          value={keyValue || ''}
          readonly
          aria-label={t('API Key')}
          class="min-w-0 flex-1 font-mono text-xs bg-bg border border-border rounded-lg px-3 py-2 text-text-main select-all"
        />
        <button
          type="button"
          onclick={() => copy(keyValue || '', 'created_key')}
          class="flex items-center gap-1.5 px-3 py-2 rounded-lg bg-surface-2 hover:bg-surface-3 border border-border text-xs font-semibold text-text-main cursor-pointer"
        >
          {#if copiedId === 'created_key'}
            <Check class="w-3.5 h-3.5 text-success" />
            <span>{t('Copied!')}</span>
          {:else}
            <Copy class="w-3.5 h-3.5" />
            <span>{t('Copy')}</span>
          {/if}
        </button>
      </div>
      <div class="pt-2">
        <button
          type="button"
          disabled={busy}
          onclick={close}
          class="w-full py-2 px-4 rounded-lg bg-brand-500 hover:bg-brand-600 text-white font-semibold text-xs transition cursor-pointer"
        >{t('Done')}</button>
      </div>
    {/if}
  </div>
</Modal>
