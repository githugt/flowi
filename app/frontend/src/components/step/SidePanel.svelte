<script lang="ts">
  import type { FlowView } from '$lib/app/types'
  import Inspector from './Inspector.svelte'
  import DataTab from './DataTab.svelte'
  import RunsTab from '../run/RunsTab.svelte'
  import Splitter from '../ui/Splitter.svelte'
  import Tabs from '../ui/Tabs.svelte'
  import { settingsTabs } from '$lib/flow/sidetabs'

  let { view, editing = true, onaddinside }: { view: FlowView; editing?: boolean; onaddinside?: (lane: number, e: MouseEvent) => void } = $props()
  let chosen = $state<'settings' | 'data' | 'runs'>('settings')
  let width = $state(320)

  // The settings are the fields of the selected step. Outside Edit they are still shown, so a step can be read, but
  // every field is disabled (the Inspector's readonly), so nothing can change it.
  // Before: they were left out outside Edit, and before that a few were greyed out while the rest still changed the step.
  const tabs = settingsTabs()
</script>

<Splitter name="flow-side" side="right" min={240} max={640} bind:width />
<aside style:width={`${width}px`}>
  <div class="bar"><Tabs label="Inspector" fill items={tabs} active={chosen} onpick={(id) => (chosen = id as typeof chosen)} /></div>
  <div class="body">
    {#if chosen === 'settings'}
      <Inspector {view} {onaddinside} readonly={!editing} />
    {:else if chosen === 'data'}
      <div class="pad"><DataTab {view} /></div>
    {:else}
      <div class="pad"><RunsTab {view} /></div>
    {/if}
  </div>
</aside>

<style>
  /* Never more than half the editor, so the canvas keeps room in a narrow window (a big text size or a high zoom). */
  aside { flex: none; max-width: 50%; display: flex; flex-direction: column; border-left: 1px solid var(--line); background: var(--bg); min-height: 0; }
  .bar { flex: none; padding: 0 var(--sp-2); }
  .body { flex: 1; min-height: 0; overflow: auto; display: flex; flex-direction: column; }
  .pad { padding: var(--sp-3); }
</style>
