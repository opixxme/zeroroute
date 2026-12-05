<!-- 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { t } from '../../lib/i18n.svelte'
  import Button from '../../lib/ui/Button.svelte'
  import Modal from '../../lib/ui/Modal.svelte'
  import type { CustomModelBulkPatch } from '../../api/client'
  import { buildCustomModelBulkPatch, buildCustomModelRenames } from './bulkEditModelsPatch'

  /** One selected custom model: its kv key and the fields the dialog edits. */
  export interface BulkEditModelRow {
    key: string
    id: string
    name?: string
    ownedBy?: string
    contextWindow?: number
    inputMultiplier?: number
    outputMultiplier?: number
    targetModel?: string
  }

  interface Props {
    isOpen: boolean
    /** Custom models only — registry rows cannot be bulk-edited. */
    models: BulkEditModelRow[]
    onClose: () => void
    onApply: (payload: { patch: CustomModelBulkPatch; renames: Record<string, string> }) => Promise<void>
  }

  let { isOpen, models, onClose, onApply }: Props = $props()

  // Blank means "leave unchanged" on every field; an explicit 0 clears a
  // multiplier. The dialog never sends a field the operator did not touch.
  let ownedBy = $state('')
  let contextWindow = $state('')
  let inputMultiplier = $state('')
  let outputMultiplier = $state('')
  let targetModel = $state('')
  let newIds = $state<Record<string, string>>({})
  let formError = $state('')
  let saving = $state(false)

  // Reset state when the dialog opens (upstream parity with the add modal).
  $effect(() => {
    if (isOpen) {
      ownedBy = ''
      contextWindow = ''
      inputMultiplier = ''
      outputMultiplier = ''
      targetModel = ''
      newIds = Object.fromEntries(models.map((m) => [m.key, m.id]))
      formError = ''
      saving = false
    }
  })

  async function handleApply() {
    if (saving) return
    const built = buildCustomModelBulkPatch({ ownedBy, contextWindow, inputMultiplier, outputMultiplier, targetModel })
    if (built.error) {
      formError = built.error
      return
    }
    const renamed = buildCustomModelRenames(models, newIds)
    if (renamed.error) {
      formError = renamed.error
      return
    }
    if (Object.keys(built.patch).length === 0 && Object.keys(renamed.renames).length === 0) {
      formError = 'No changes given'
      return
    }
    saving = true
    formError = ''
    try {
      await onApply({ patch: built.patch, renames: renamed.renames })
    } catch (err) {
      formError = err instanceof Error ? err.message : String(err)
    } finally {
      saving = false
    }
  }

  const inputClass =
    'w-full px-3 py-2 text-sm border border-border rounded-lg bg-background focus:outline-none focus:border-primary'
  const labelClass = 'text-sm font-medium mb-1.5 block'
</script>

<Modal {isOpen} {onClose} title={t(`Edit ${models.length} model${models.length === 1 ? '' : 's'}`)} size="lg">
  <div class="flex flex-col gap-4">
    <p class="text-xs text-text-muted">
      {t('Blank fields are left unchanged. A multiplier of 0 clears it. Renames move the model and every combo, key allowlist and alias that names it.')}
    </p>

    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
      <div>
        <label class={labelClass} for="bulk-model-owned-by">{t('Owned by')}</label>
        <input id="bulk-model-owned-by" type="text" bind:value={ownedBy} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-model-context">{t('Context window')}</label>
        <input id="bulk-model-context" type="number" min="0" step="1" bind:value={contextWindow} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-model-input-mult">{t('Input multiplier')}</label>
        <input id="bulk-model-input-mult" type="number" min="0" step="any" bind:value={inputMultiplier} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-model-output-mult">{t('Output multiplier')}</label>
        <input id="bulk-model-output-mult" type="number" min="0" step="any" bind:value={outputMultiplier} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div class="sm:col-span-2">
        <label class={labelClass} for="bulk-model-target">{t('Target model')}</label>
        <input id="bulk-model-target" type="text" bind:value={targetModel} placeholder={t('e.g. openai/gpt-4o or a combo name — leave unchanged')} class={inputClass} />
        <p class="text-[11px] text-text-muted mt-1">
          {t('Re-points every selected model at one upstream model. The target is validated and cycle-checked; a model cannot point at itself or through a combo back to itself.')}
        </p>
      </div>
    </div>

    <div>
      <span class={labelClass}>{t('Model name')}</span>
      <div class="flex flex-col gap-2 max-h-56 overflow-y-auto pr-1">
        {#each models as model (model.key)}
          <div class="flex items-center gap-2">
            <span class="min-w-0 flex-1 truncate font-mono text-xs text-text-muted" title={model.key}>{model.id}</span>
            <input
              type="text"
              value={newIds[model.key] ?? model.id}
              oninput={(e) => {
                newIds = { ...newIds, [model.key]: (e.target as HTMLInputElement).value }
              }}
              aria-label={t(`New name for ${model.id}`)}
              class="w-56 max-w-[55%] px-2 py-1.5 text-sm border border-border rounded-lg bg-background focus:outline-none focus:border-primary"
            />
          </div>
        {/each}
      </div>
    </div>

    {#if formError}
      <p class="text-sm text-danger" role="alert">{formError}</p>
    {/if}

    <div class="flex justify-end gap-2">
      <Button variant="secondary" onclick={onClose} disabled={saving}>{t('Cancel')}</Button>
      <Button variant="primary" onclick={handleApply} loading={saving} disabled={saving}>
        {saving ? t('Applying…') : t('Apply')}
      </Button>
    </div>
  </div>
</Modal>
