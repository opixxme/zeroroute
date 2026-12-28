<!-- 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { t } from '../../lib/i18n.svelte'
  import Button from '../../lib/ui/Button.svelte'
  import Modal from '../../lib/ui/Modal.svelte'
  import type { APIKeyPolicy } from '../../api/client'
  import {
    buildApiKeyBulkPatch,
    type BulkKeysForm,
    type BulkLimitKindChoice,
    type BulkTriState,
  } from './bulkEditKeysPatch'

  interface Props {
    isOpen: boolean
    count: number
    onClose: () => void
    onApply: (payload: { patch: Omit<APIKeyPolicy, 'permissions'> }) => Promise<void>
  }

  let { isOpen, count, onClose, onApply }: Props = $props()

  // Blank means "leave unchanged" on every field — the one exception is the
  // "Budget counted in" select, whose "All set limits" choice sends an
  // explicit empty string to clear the choice back to "not chosen".
  let limitKind = $state<BulkLimitKindChoice>('unchanged')
  let dailyCostLimit = $state<number | '' | undefined>('')
  let requestLimit = $state<number | '' | undefined>('')
  let requestResetInterval = $state<number | '' | undefined>('')
  let tokenQuota = $state<number | '' | undefined>('')
  let rateLimitRpm = $state<number | '' | undefined>('')
  let rateLimitTpm = $state<number | '' | undefined>('')
  let rateLimitConcurrency = $state<number | '' | undefined>('')
  let rateLimitRph = $state<number | '' | undefined>('')
  let rateLimitRpd = $state<number | '' | undefined>('')
  let queueTimeoutMs = $state<number | '' | undefined>('')
  let limitMicros = $state<number | '' | undefined>('')
  let limitTokens = $state<number | '' | undefined>('')
  let budgetPeriod = $state('')
  let alertPct = $state<number | '' | undefined>('')
  let hardCutoff = $state<BulkTriState>('unchanged')
  let expiresAt = $state('')
  let planId = $state('')
  let allowedProviders = $state('')
  let allowedCombos = $state('')
  let allowedKinds = $state('')
  let ipWhitelist = $state('')
  let systemPrompt = $state('')
  let formError = $state('')
  let saving = $state(false)

  $effect(() => {
    if (isOpen) {
      limitKind = 'unchanged'
      dailyCostLimit = ''
      requestLimit = ''
      requestResetInterval = ''
      tokenQuota = ''
      rateLimitRpm = ''
      rateLimitTpm = ''
      rateLimitConcurrency = ''
      rateLimitRph = ''
      rateLimitRpd = ''
      queueTimeoutMs = ''
      limitMicros = ''
      limitTokens = ''
      budgetPeriod = ''
      alertPct = ''
      hardCutoff = 'unchanged'
      expiresAt = ''
      planId = ''
      allowedProviders = ''
      allowedCombos = ''
      allowedKinds = ''
      ipWhitelist = ''
      systemPrompt = ''
      formError = ''
      saving = false
    }
  })

  function form(): BulkKeysForm {
    return {
      limitKind,
      dailyCostLimit: String(dailyCostLimit ?? ''),
      requestLimit: String(requestLimit ?? ''),
      requestResetInterval: String(requestResetInterval ?? ''),
      tokenQuota: String(tokenQuota ?? ''),
      rateLimitRpm: String(rateLimitRpm ?? ''),
      rateLimitTpm: String(rateLimitTpm ?? ''),
      rateLimitConcurrency: String(rateLimitConcurrency ?? ''),
      rateLimitRph: String(rateLimitRph ?? ''),
      rateLimitRpd: String(rateLimitRpd ?? ''),
      queueTimeoutMs: String(queueTimeoutMs ?? ''),
      limitMicros: String(limitMicros ?? ''),
      limitTokens: String(limitTokens ?? ''),
      budgetPeriod,
      alertPct: String(alertPct ?? ''),
      hardCutoff,
      expiresAt,
      planId,
      allowedProviders,
      allowedCombos,
      allowedKinds,
      ipWhitelist,
      systemPrompt,
    }
  }

  async function handleApply() {
    if (saving) return
    const built = buildApiKeyBulkPatch(form())
    if (built.error) {
      formError = built.error
      return
    }
    if (Object.keys(built.patch).length === 0) {
      formError = 'No changes given'
      return
    }
    saving = true
    formError = ''
    try {
      await onApply({ patch: built.patch })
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

<Modal {isOpen} {onClose} title={t(`Edit ${count} key${count === 1 ? '' : 's'}`)} size="lg">
  <div class="flex flex-col gap-4">
    <p class="text-xs text-text-muted">
      {t('Blank fields are left unchanged. An explicit 0 clears a cap. The key material, the secret and the permission map are never changed in bulk — name, metadata and the model allowlist stay in the single-key edit dialog.')}
    </p>

    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
      <div>
        <label class={labelClass} for="bulk-keys-limit-kind">{t('Budget counted in')}</label>
        <select id="bulk-keys-limit-kind" bind:value={limitKind} class={inputClass}>
          <option value="unchanged">{t('Leave unchanged')}</option>
          <option value="">{t('All set limits')}</option>
          <option value="tokens">{t('Tokens')}</option>
          <option value="cost">{t('USD')}</option>
          <option value="requests">{t('Requests')}</option>
        </select>
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-daily-cost">{t('Daily USD limit')}</label>
        <input id="bulk-keys-daily-cost" type="number" min="0" step="any" bind:value={dailyCostLimit} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-request-limit">{t('Request limit')}</label>
        <input id="bulk-keys-request-limit" type="number" min="0" step="1" bind:value={requestLimit} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-request-window">{t('Request window (minutes)')}</label>
        <input id="bulk-keys-request-window" type="number" min="0" step="1" bind:value={requestResetInterval} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-token-quota">{t('Token quota')}</label>
        <input id="bulk-keys-token-quota" type="number" min="0" step="1" bind:value={tokenQuota} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-rpm">{t('Rate limit (RPM)')}</label>
        <input id="bulk-keys-rpm" type="number" min="0" step="1" bind:value={rateLimitRpm} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-tpm">{t('Rate limit (TPM)')}</label>
        <input id="bulk-keys-tpm" type="number" min="0" step="1" bind:value={rateLimitTpm} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-conc">{t('Concurrency')}</label>
        <input id="bulk-keys-conc" type="number" min="0" step="1" bind:value={rateLimitConcurrency} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-rph">{t('Rate limit (requests/hour)')}</label>
        <input id="bulk-keys-rph" type="number" min="0" step="1" bind:value={rateLimitRph} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-rpd">{t('Rate limit (requests/day)')}</label>
        <input id="bulk-keys-rpd" type="number" min="0" step="1" bind:value={rateLimitRpd} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-queue">{t('Queue timeout (ms)')}</label>
        <input id="bulk-keys-queue" type="number" min="0" step="1" bind:value={queueTimeoutMs} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-limit-micros">{t('Budget (USD micros)')}</label>
        <input id="bulk-keys-limit-micros" type="number" min="0" step="1" bind:value={limitMicros} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-limit-tokens">{t('Budget (tokens)')}</label>
        <input id="bulk-keys-limit-tokens" type="number" min="0" step="1" bind:value={limitTokens} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-budget-period">{t('Budget period')}</label>
        <select id="bulk-keys-budget-period" bind:value={budgetPeriod} class={inputClass}>
          <option value="">{t('Leave unchanged')}</option>
          <option value="daily">{t('Daily')}</option>
          <option value="weekly">{t('Weekly')}</option>
          <option value="monthly">{t('Monthly')}</option>
          <option value="total">{t('Total')}</option>
        </select>
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-alert">{t('Alert %')}</label>
        <input id="bulk-keys-alert" type="number" min="0" max="100" step="1" bind:value={alertPct} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-hard-cutoff">{t('Hard cutoff')}</label>
        <select id="bulk-keys-hard-cutoff" bind:value={hardCutoff} class={inputClass}>
          <option value="unchanged">{t('Leave unchanged')}</option>
          <option value="on">{t('On')}</option>
          <option value="off">{t('Off')}</option>
        </select>
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-expires">{t('Expires at')}</label>
        <input id="bulk-keys-expires" type="text" bind:value={expiresAt} placeholder={t('RFC3339 or YYYY-MM-DD — leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-plan">{t('Plan ID')}</label>
        <input id="bulk-keys-plan" type="text" bind:value={planId} placeholder={t('Leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-allowed-providers">{t('Allowed providers (JSON array)')}</label>
        <input id="bulk-keys-allowed-providers" type="text" bind:value={allowedProviders} placeholder={t('e.g. ["openai"] — leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-allowed-combos">{t('Allowed combos (JSON array)')}</label>
        <input id="bulk-keys-allowed-combos" type="text" bind:value={allowedCombos} placeholder={t('e.g. ["Gretonger"] — leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-allowed-kinds">{t('Allowed kinds (JSON array)')}</label>
        <input id="bulk-keys-allowed-kinds" type="text" bind:value={allowedKinds} placeholder={t('e.g. ["llm"] — leave unchanged')} class={inputClass} />
      </div>
      <div>
        <label class={labelClass} for="bulk-keys-ip">{t('IP allowlist (JSON array)')}</label>
        <input id="bulk-keys-ip" type="text" bind:value={ipWhitelist} placeholder={t('e.g. ["1.2.3.4"] — leave unchanged')} class={inputClass} />
      </div>
      <div class="sm:col-span-2">
        <label class={labelClass} for="bulk-keys-system-prompt">{t('System prompt')}</label>
        <input id="bulk-keys-system-prompt" type="text" bind:value={systemPrompt} placeholder={t('Leave unchanged')} class={inputClass} />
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
