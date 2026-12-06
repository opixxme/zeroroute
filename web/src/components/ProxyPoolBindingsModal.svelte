<!-- 9RouterX — all source code port and modification by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { t } from '../lib/i18n.svelte'
  import { api, type ProxyPool, type ProxyPoolBindings } from '../api/client'
  import { notifications } from '../lib/notifications'
  import Badge from '../lib/ui/Badge.svelte'
  import Button from '../lib/ui/Button.svelte'
  import Modal from '../lib/ui/Modal.svelte'

  interface Props {
    /** Null closes the modal. The pool object is the card the operator clicked. */
    pool: ProxyPool | null
    onClose: () => void
    /** Called after a successful unbind so the pool list can refresh its counts. */
    onUnbound: () => void
  }

  let { pool, onClose, onUnbound }: Props = $props()

  let bindings = $state<ProxyPoolBindings | null>(null)
  let loading = $state(false)
  let loadError = $state('')
  let unbindingId = $state<string | null>(null)
  let unbindingAll = $state(false)

  // Fresh state on every open: a re-opened modal must not show the previous
  // pool's rows while the new list loads.
  $effect(() => {
    if (pool) {
      bindings = null
      loadError = ''
      loadBindings()
    }
  })

  async function loadBindings() {
    if (!pool) return
    loading = true
    loadError = ''
    try {
      bindings = await api.getProxyPoolBindings(pool.id)
    } catch (err) {
      loadError = err instanceof Error ? err.message : String(err)
    } finally {
      loading = false
    }
  }

  async function unbind(ids: string[], all: boolean) {
    if (!pool || !bindings) return
    if (all) {
      const n = bindings.connections.length
      if (!confirm(t('Unbind') + ` ${n} ` + t('account(s) from this pool? They will go direct until a pool is assigned again.'))) return
    }
    if (all) unbindingAll = true
    else unbindingId = ids[0]
    try {
      const res = await api.unbindProxyPool(pool.id, all ? undefined : ids)
      notifications.success(t('Unbound') + ` ${res.unbound} ` + t('account(s).'))
      onUnbound()
      await loadBindings()
    } catch (err) {
      notifications.error(t('Unbind failed') + `: ${err instanceof Error ? err.message : String(err)}`)
    } finally {
      unbindingId = null
      unbindingAll = false
    }
  }

  function sourceLabel(source: string): string {
    return source === 'proxyPoolId' ? t('account setting') : t('provider data')
  }
</script>

<Modal isOpen={pool !== null} title={pool ? `${t('Pool bindings')} — ${pool.name}` : t('Pool bindings')} size="lg" {onClose}>
  {#snippet footer()}
    <Button variant="ghost" onclick={onClose}>{t('Close')}</Button>
  {/snippet}

  {#if loading && !bindings}
    <p class="text-sm text-text-muted">{t('Loading bindings…')}</p>
  {:else if loadError}
    <p class="text-sm text-red-500">{loadError}</p>
    <div class="mt-3">
      <Button variant="secondary" size="sm" onclick={loadBindings}>{t('Retry')}</Button>
    </div>
  {:else if bindings}
    {#if bindings.connections.length === 0 && bindings.strategies.length === 0 && bindings.rotatingProviders.length === 0}
      <p class="text-sm text-text-muted">{t('Nothing is bound to this pool — it can be deleted.')}</p>
    {:else}
      {#if bindings.connections.length > 0}
        <div class="flex items-center justify-between gap-2">
          <h3 class="text-sm font-medium text-text-main">
            {t('Accounts using this pool')} ({bindings.connections.length})
          </h3>
          <Button
            variant="danger"
            size="sm"
            disabled={unbindingAll || unbindingId !== null}
            loading={unbindingAll}
            onclick={() => unbind([], true)}
          >
            {t('Unbind all')} ({bindings.connections.length})
          </Button>
        </div>
        <ul class="mt-2 space-y-2">
          {#each bindings.connections as conn (conn.id)}
            <li class="flex items-center gap-2 rounded-lg border border-border bg-surface-2 px-3 py-2">
              <div class="min-w-0 flex-1">
                <p class="truncate text-sm font-medium text-text-main">{conn.name || conn.id}</p>
                <p class="truncate text-xs text-text-muted">
                  {conn.provider} · {sourceLabel(conn.source)}
                </p>
              </div>
              <Badge variant={conn.isActive ? 'success' : 'default'} size="sm">
                {conn.isActive ? t('active') : t('inactive')}
              </Badge>
              <Button
                variant="ghost"
                size="sm"
                disabled={unbindingAll || unbindingId !== null}
                loading={unbindingId === conn.id}
                onclick={() => unbind([conn.id], false)}
              >
                {t('Unbind')}
              </Button>
            </li>
          {/each}
        </ul>
      {/if}

      {#if bindings.strategies.length > 0}
        <div class="mt-4">
          <h3 class="text-sm font-medium text-text-main">{t('Pinned by provider strategy')}</h3>
          <p class="mt-1 text-xs text-text-muted">
            {t('These providers pin this pool in their strategy — change the pinned pool on the provider page, proxy strategy section. Unbinding accounts does not touch this.')}
          </p>
          <div class="mt-2 flex flex-wrap gap-1.5">
            {#each bindings.strategies as provider (provider)}
              <Badge size="sm">{provider}</Badge>
            {/each}
          </div>
        </div>
      {/if}

      {#if bindings.rotatingProviders.length > 0}
        <div class="mt-4">
          <h3 class="text-sm font-medium text-text-main">{t('Pool rotation is active')}</h3>
          <p class="mt-1 text-xs text-text-muted">
            {t('While rotation is active in these providers, any active pool counts as bound — turn rotation off there, or deactivate this pool first.')}
          </p>
          <div class="mt-2 flex flex-wrap gap-1.5">
            {#each bindings.rotatingProviders as rp (rp.provider)}
              <Badge size="sm">{rp.provider} ({rp.strategy})</Badge>
            {/each}
          </div>
        </div>
      {/if}
    {/if}
  {/if}
</Modal>
