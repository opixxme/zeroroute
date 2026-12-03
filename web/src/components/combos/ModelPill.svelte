<!-- 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { t } from '../../lib/i18n.svelte'
  import { Brain, Check, Eye } from 'lucide-svelte'

  interface Props {
    label: string
    value: string
    isAdded: boolean
    /** Flattened out of the model's caps so the props compare by value: an
     *  object prop is a fresh identity on every picker rebuild and reads as a
     *  change to all ~1000 pills at once. */
    vision?: boolean
    reasoning?: boolean
    /** One handler for the whole list, so a pill is never handed a fresh
     *  closure per render pass. */
    onToggle: (value: string) => void
    /** Flattened boolean for the same reason as caps: the picker marks a
     *  model the gateway saw refuse with a 410, so the operator knows before
     *  putting it in a combo. */
    deprecated?: boolean
    /** Dead/alive probe outcome for this pill (undefined = not tested).
     * Flattened primitives for the same reason as caps above. */
    testOk?: boolean
    testActive?: boolean
    testLatencyMs?: number
    testError?: string
    /** Already in the combo being edited: the probe run skips this pill, so
     * it never gets a red/green outcome — it reads blue instead. Only the
     * combo picker passes this; other targets keep the plain added style. */
    testSkipped?: boolean
  }

  let { label, value, isAdded, vision = false, reasoning = false, onToggle, deprecated = false, testOk, testActive = false, testLatencyMs, testError, testSkipped = false }: Props = $props()

  function handleClick() {
    onToggle(value)
  }

  // A pill with a solid fill (blue = already in the combo, green = probed
  // alive, red = probed dead, brand = added) takes white icons; a plain
  // pill keeps the tinted ones.
  let isColored = $derived(testSkipped || testOk !== undefined || isAdded)
</script>

<button
  type="button"
  {value}
  onclick={handleClick}
  class={`px-2 py-1 rounded-xl text-xs font-medium transition-all border hover:cursor-pointer flex items-center gap-1 ${
    testSkipped
      ? 'bg-blue-500 text-white border-blue-500 hover:bg-blue-600'
      : testOk === true
        ? 'bg-green-500 text-white border-green-500 hover:bg-green-600'
        : testOk === false
          ? 'bg-red-500 text-white border-red-500 hover:bg-red-600'
          : isAdded
            ? 'bg-brand-500 text-white border-brand-500 hover:bg-brand-600'
            : 'bg-surface border-border text-text-main hover:border-brand-500/50 hover:bg-brand-500/5'
  } ${testActive && !testSkipped ? 'ring-2 ring-brand-500/60' : ''}`}
  title={testSkipped ? t('Already in combo — skipped by the test') : undefined}
>
  {#if isAdded}
    <Check class="w-3 h-3 shrink-0" />
  {/if}
  <span class="min-w-0 truncate">{label}</span>
  {#if testActive && !testSkipped}
    <span
      class="material-symbols-outlined animate-spin text-[13px] leading-none shrink-0 {isColored ? 'text-white/90' : 'text-brand-500'}"
      title={t('Testing...')}
      aria-label={t('Testing...')}
    >progress_activity</span>
  {:else if !testSkipped && testOk !== undefined}
    <span
      class="material-symbols-outlined text-[13px] leading-none shrink-0 text-white/90"
      title={testOk ? `Alive · ${testLatencyMs ?? 0}ms` : `Dead · ${testError || 'Failed'}`}
      aria-label={testOk ? `Alive · ${testLatencyMs ?? 0}ms` : `Dead · ${testError || 'Failed'}`}
    >{testOk ? 'check_circle' : 'cancel'}</span>
  {/if}
  {#if vision}
    <Eye class={isColored ? 'w-3 h-3 text-white/90 shrink-0' : 'w-3 h-3 text-blue-500 shrink-0'} title={t('Vision — Supports image input')} />
  {/if}
  {#if reasoning}
    <Brain class={isColored ? 'w-3 h-3 text-white/90 shrink-0' : 'w-3 h-3 text-amber-500 shrink-0'} title={t('Reasoning / Thinking')} />
  {/if}
  {#if deprecated}
    <span
      class="material-symbols-outlined text-[13px] leading-none shrink-0 {isColored ? 'text-white/90' : 'text-warning'}"
      title={t('Deprecated — this model was retired by the provider and cannot serve a request')}
      aria-label={t('Deprecated')}
    >error</span>
  {/if}
</button>