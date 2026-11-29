<script lang="ts">
  import { untrack } from 'svelte'
  import type { FlowView } from './lib/types'
  import Inspector from './Inspector.svelte'
  import DataTab from './DataTab.svelte'
  import RunsTab from './RunsTab.svelte'
  import Splitter from './Splitter.svelte'
  import Tabs from './Tabs.svelte'
  import { settingsTabs } from './lib/sidetabs'

  let { view, editing = true, onaddinside }: { view: FlowView; editing?: boolean; onaddinside?: (lane: number, e: MouseEvent) => void } = $props()
  let chosen = $state<'settings' | 'data' | 'runs'>('settings')
  let width = $state(320)

  // The settings are the fields of the selected step, and they change it. Outside Edit they are not shown at all
  // (Data and Runs stay: they only read), and turning Edit on brings the settings back to the front.
  // Before: with Edit off the fields stayed on screen, a few greyed out while the rest still changed the step.
  const tabs = $derived(settingsTabs(editing))
  const tab = $derived(tabs.some((t) => t.id === chosen) ? chosen : tabs[0].id)
  let wasEditing = untrack(() => editing)
  $effect(() => {
    if (editing && !wasEditing) chosen = 'settings'
    wasEditing = editing
  })
</script>

<Splitter name="flow-side" side="right" min={240} max={640} bind:width />
<aside style:width={`${width}px`}>
  <div class="bar"><Tabs label="Inspector" fill items={tabs} active={tab} onpick={(id) => (chosen = id as typeof chosen)} /></div>
  <div class="body">
    {#if tab === 'settings'}
      <Inspector {view} {onaddinside} />
    {:else if tab === 'data'}
      <div class="pad"><DataTab {view} /></div>
    {:else}
      <div class="pad"><RunsTab {view} /></div>
    {/if}
  </div>
</aside>

<style>
  aside { flex: none; display: flex; flex-direction: column; border-left: 1px solid var(--line); background: var(--bg); min-height: 0; }
  .bar { flex: none; padding: 0 8px; }
  .body { flex: 1; min-height: 0; overflow: auto; display: flex; flex-direction: column; }
  .pad { padding: 12px; }
</style>
