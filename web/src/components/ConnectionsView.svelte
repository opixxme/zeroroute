<!-- 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import ConnectionsView from './connections/ConnectionsView.svelte'
  import type { ConnectionSummary, ProviderNode } from '../api/client'

  interface Props {
    connectionSummary: ConnectionSummary
    refreshRevision?: number
    providerNodes?: ProviderNode[]
    onRefresh: () => void
  }

  let props: Props = $props()
</script>

<ConnectionsView {...props} />
