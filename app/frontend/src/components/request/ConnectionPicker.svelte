<script lang="ts">
  // The named services a request can start its address with, offered while the address box is empty: pick one and its address is written into the box
  // (the request notes the name), ready for the rest of the path. Once something is typed the picker goes (the address says what it is),
  // and the buttons that need an address (check the connection, the code, the chain builder) take its place in the bar.
  import { onMount } from 'svelte'
  import { onEvent } from '$lib/app/events'
  import { ConnectionsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { connectionItems } from '$lib/request/connectionpicker'
  import Button from '../ui/Button.svelte'
  import Icon from '../display/Icon.svelte'
  import Menu from '../ui/Menu.svelte'
  import type { ConnectionChoice } from '$lib/app/types'

  let { node, onpick }: { node: string; onpick: (name: string) => void } = $props()

  let choices = $state<ConnectionChoice[]>([])
  const refresh = () => ConnectionsService.ForRequest(node).then((c) => (choices = (c ?? [])), () => (choices = []))
  onMount(() => {
    void refresh()
    return onEvent('connections', () => void refresh())
  })

  let at = $state<MenuAt | null>(null)
  const items = $derived(connectionItems(choices, onpick, () => app.openScreen('screen:connections', 'Connections')))
</script>

<span class="conn">
  <Button small variant="ghost" aria-haspopup="menu" aria-expanded={!!at} title="Start the address with a named connection" onclick={(e) => (at = anchorAt(e.currentTarget.getBoundingClientRect()))}>
    <Icon name="globe" size="sm" /> Connections <Icon name="chevd" size="xs" />
  </Button>
  {#if at}<Menu {at} minWidth={260} label="Connections" {items} onclose={() => (at = null)} />{/if}
</span>

<style>
  /* One of the segments of the address field, set apart from the next by the same hairline as the method. */
  .conn { display: flex; align-items: center; align-self: stretch; flex: none; padding: 0 var(--sp-1); border-right: 1px solid var(--line); white-space: nowrap; }
</style>
