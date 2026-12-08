<!-- 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id -->
<!-- ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx) -->
<script lang="ts">
  import CombosView from './combos/CombosView.svelte'
  import type { Combo, ConnectionSummary, ProviderNode } from '../api/client'

  interface Props {
    combos?: Combo[]
    connectionSummary: ConnectionSummary
    providerNodes?: ProviderNode[]
    onRefresh: () => void
    isCreatingOpen?: boolean
  }

  let {
    combos = [],
    connectionSummary,
    providerNodes = [],
    onRefresh,
    isCreatingOpen = $bindable(false),
  }: Props = $props()
</script>

<CombosView
  {combos}
  {connectionSummary}
  {providerNodes}
  {onRefresh}
  bind:isCreatingOpen
/>
