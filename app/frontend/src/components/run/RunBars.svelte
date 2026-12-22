<script lang="ts">
  // The latest runs of a flow, oldest first: red for one that failed, taller for one that took longer. With `onpick`
  // each bar is a button that opens its run.
  import { barHeights, barsLabel, type RunBar } from '$lib/run/runbars'

  let {
    bars,
    ids = [],
    selected = '',
    medianMs = 0,
    onpick,
  }: {
    bars: RunBar[]
    /** The saved run of each bar, in the same order. */
    ids?: string[]
    selected?: string
    /** How long a run usually takes, drawn as a line across the bars; 0 for none. */
    medianMs?: number
    onpick?: (id: string) => void
  } = $props()
  const heights = $derived(barHeights(bars))
  // The tallest bar is the longest run, so the line sits where a run of the median time would end.
  const median = $derived(medianMs ? Math.min(1, medianMs / Math.max(1, ...bars.map((b) => b.ms))) : 0)
</script>

{#if onpick}
  <div class="bars pickable" role="group" aria-label={barsLabel(bars)}>
    {#if median}<span class="median" style:bottom="{median * 100}%" title="The usual time of a run"></span>{/if}
    {#each bars as b, i (i)}
      <button class="bar" class:failed={b.failed} class:passed={b.status === 'passed'} class:on={ids[i] === selected} style:height="{heights[i] * 100}%" title="{b.status} · {b.took}" aria-label="Open the run that {b.status || 'did not finish'} in {b.took}" aria-pressed={ids[i] === selected} onclick={() => onpick(ids[i])}></button>
    {/each}
  </div>
{:else}
  <div class="bars" role="img" aria-label={barsLabel(bars)}>
    {#each bars as b, i (i)}
      <span class="bar" class:failed={b.failed} class:passed={b.status === 'passed'} style:height="{heights[i] * 100}%" title="{b.status} · {b.took}"></span>
    {/each}
  </div>
{/if}

<style>
  .bars { display: flex; align-items: flex-end; gap: var(--sp-0-5); height: 36px; margin: 0 0 var(--sp-1); }
  .bar { flex: 1; max-width: 16px; border-radius: var(--r-sm) var(--r-sm) 0 0; background: var(--muted); transform-origin: bottom; animation: grow var(--t-slow) var(--ease-out); }
  .pickable { position: relative; height: 52px; border-bottom: 1px solid var(--line); }
  .pickable .bar { max-width: none; min-width: 0; padding: 0; border: 0; opacity: 0.7; }
  .pickable .bar:hover, .pickable .bar.on { opacity: 1; }
  .pickable .bar.on { outline: 2px solid var(--text); }
  .median { position: absolute; left: 0; right: 0; border-top: 1px dashed var(--muted); pointer-events: none; }
  .bar.passed { background: var(--ok); }
  .bar.failed { background: var(--fail); }
  @keyframes grow { from { transform: scaleY(0); } }
</style>
