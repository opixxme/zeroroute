<!-- 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import { api, type ConnectionSummary, type ProviderNode, type ProviderNodeLimitsPatch } from '../../api/client'
  import { notifications } from '../../lib/notifications'
  import { hasAnyNodeLimitPatch } from '../../lib/node-limits'
  import ProvidersOverviewGrid from './ProvidersOverviewGrid.svelte'
  import ProviderDetailView from './ProviderDetailView.svelte'
  import AddCompatibleNodeModal from './AddCompatibleNodeModal.svelte'
  import type { ProviderStatusFilter } from './types'
  import { runBoundedSweep } from './boundedSweep'

  interface Props {
    connectionSummary: ConnectionSummary
    refreshRevision?: number
    providerNodes?: ProviderNode[]
    onRefresh: () => void
    selectedProviderId?: string | null
    onSelectProvider?: (id: string) => void
    onBackToOverview?: () => void
    /** Opens the provider-import surface. */
    onImport?: () => void
    /**
     * Status filter, lifted to the app shell so the health cards on the
     * landing page can open this tab pre-filtered. Defaults to 'all'.
     */
    statusFilter?: ProviderStatusFilter
  }

  let {
    connectionSummary,
    refreshRevision = 0,
    providerNodes = [],
    onRefresh,
    onImport = () => {},
    selectedProviderId = $bindable(null),
    statusFilter = $bindable<ProviderStatusFilter>('all'),
    onSelectProvider,
    onBackToOverview
  }: Props = $props()

  let showAddNodeModal = $state(false)

  // The dialog owns the protocol choice now (#182), so opening it takes no
  // argument — passing one through onclick would hand this a MouseEvent.
  function openAddNodeModal() {
    showAddNodeModal = true
  }

  async function handleToggleAll(providerId: string, newActive: boolean) {
    try {
      const conns = await api.getConnections(providerId)
      const result = await runBoundedSweep(conns, async (conn) => {
        await api.updateConnection(conn.id, { isActive: newActive ? 1 : 0 })
        return true
      }, { delayMs: 0 })
      if (result.failed) notifications.error(`${result.failed} account(s) could not be updated.`)
      onRefresh()
    } catch (error) {
      notifications.error(error instanceof Error ? error.message : 'Could not load provider accounts.')
    }
  }

  async function handleCreateNode(data: {
    name: string
    prefix: string
    baseUrl: string
    apiType?: 'chat' | 'responses'
    type: string
    urlSuffix: string
    limits: ProviderNodeLimitsPatch
  }) {
    try {
      const node = await api.createProviderNode({
        name: data.name,
        prefix: data.prefix,
        baseUrl: data.baseUrl,
        apiType: data.apiType,
        type: data.type as unknown as string,
        urlSuffix: data.urlSuffix || undefined
      })
      // The limits endpoint needs the id the create just answered with, so this is
      // deliberately a second request: a node whose limits failed to save is still a
      // working node, and saying so beats losing the create with it.
      if (hasAnyNodeLimitPatch(data.limits)) {
        try {
          await api.setProviderNodeLimits(node.id, data.limits)
        } catch (err) {
          notifications.info(
            `Provider node created, but its capacity limits did not save: ${err instanceof Error ? err.message : String(err)}`,
          )
        }
      }
      showAddNodeModal = false
      onRefresh()
      selectedProviderId = node.id
      onSelectProvider?.(node.id)
    } catch (err) {
      notifications.error(`Failed to add provider node: ${err instanceof Error ? err.message : String(err)}`)
    }
  }
</script>

{#if selectedProviderId}
  <ProviderDetailView
    providerId={selectedProviderId}
    {refreshRevision}
    {providerNodes}
    onBack={() => {
      selectedProviderId = null
      onBackToOverview?.()
    }}
    {onRefresh}
    {onSelectProvider}
  />
{:else}
  <ProvidersOverviewGrid
    {connectionSummary}
    {providerNodes}
    bind:statusFilter
    onSelectProvider={(id) => {
      selectedProviderId = id
      onSelectProvider?.(id)
    }}
    onToggleAll={handleToggleAll}
    onAddCustom={openAddNodeModal}
    onImport={onImport}
    {onRefresh}
  />
{/if}

<AddCompatibleNodeModal
  isOpen={showAddNodeModal}
  type="openai-compatible"
  allowedTypes={['openai-compatible', 'anthropic-compatible']}
  onClose={() => (showAddNodeModal = false)}
  onSubmit={handleCreateNode}
/>
