<!-- 9RouterX — derived from the work of https://github.com/yanstd888/ — port and modifications by the maintainers — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { t } from '../../lib/i18n.svelte'
  import type { ConnectionHealth } from './connectionHealth'
  import type { ProviderStatusFilter } from './types'

  interface Props {
    health: ConnectionHealth
    /** Clicking a card opens the providers tab pre-filtered to that card. */
    onSelect?: (filter: ProviderStatusFilter) => void
  }

  let { health, onSelect }: Props = $props()

  interface Card {
    key: string
    label: string
    value: number
    icon: string
    valueClass: string
    iconClass: string
    filter: ProviderStatusFilter
    title: string
  }

  // The numbers come straight from `health` — this component never counts
  // anything itself, so the cards and the provider list cannot disagree.
  let cards = $derived<Card[]>([
    {
      key: 'total',
      label: t('Total Connections'),
      value: health.total,
      icon: 'database',
      valueClass: 'text-text-main',
      iconClass: 'bg-brand-500/10 text-brand-500',
      filter: 'all',
      title: t('Show all providers'),
    },
    {
      key: 'alive',
      label: t('Alive'),
      value: health.alive,
      icon: 'check_circle',
      valueClass: 'text-emerald-600 dark:text-emerald-400',
      iconClass: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
      filter: 'connected',
      title: t('Show alive providers'),
    },
    {
      key: 'dead',
      label: t('Dead'),
      value: health.dead,
      icon: 'cancel',
      valueClass: 'text-red-600 dark:text-red-400',
      iconClass: 'bg-red-500/10 text-red-600 dark:text-red-400',
      filter: 'error',
      title: t('Show providers with errors'),
    },
    {
      key: 'noKey',
      label: t('No API Key'),
      value: health.noKey,
      icon: 'key_off',
      valueClass: 'text-amber-600 dark:text-amber-400',
      iconClass: 'bg-amber-500/10 text-amber-600 dark:text-amber-400',
      filter: 'no_key',
      title: t('Show providers without an API key'),
    },
  ])
</script>

<div class="flex flex-col gap-3">
  <h2 class="text-sm font-semibold text-text-main">{t('Connection Health')}</h2>
  <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
    {#each cards as card (card.key)}
      <button
        type="button"
        onclick={() => onSelect?.(card.filter)}
        title={card.title}
        class="flex items-center gap-3 rounded-xl border border-border bg-surface p-3 text-left transition-colors hover:border-brand-500/40 cursor-pointer sm:p-4"
      >
        <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg {card.iconClass}">
          <span class="material-symbols-outlined text-[20px] leading-none">{card.icon}</span>
        </span>
        <span class="min-w-0">
          <span class="block truncate text-2xl font-semibold leading-none {card.valueClass}">
            {card.value.toLocaleString()}
          </span>
          <span class="mt-1 block truncate text-xs text-text-muted">{card.label}</span>
        </span>
      </button>
    {/each}
  </div>
</div>
