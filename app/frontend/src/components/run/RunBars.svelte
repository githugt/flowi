<script lang="ts">
  // The latest runs of a flow, oldest first: red for one that failed, taller for one that took longer.
  import { barHeights, barsLabel, type RunBar } from '$lib/run/runbars'

  let { bars }: { bars: RunBar[] } = $props()
  const heights = $derived(barHeights(bars))
</script>

<div class="bars" role="img" aria-label={barsLabel(bars)}>
  {#each bars as b, i (i)}
    <span class="bar" class:failed={b.failed} class:passed={b.status === 'passed'} style:height="{heights[i] * 100}%" title="{b.status} · {b.took}"></span>
  {/each}
</div>

<style>
  .bars { display: flex; align-items: flex-end; gap: var(--sp-0-5); height: 36px; margin: 0 0 var(--sp-1); }
  .bar { flex: 1; max-width: 16px; border-radius: var(--r-sm) var(--r-sm) 0 0; background: var(--muted); transform-origin: bottom; animation: grow var(--t-slow) var(--ease-out); }
  .bar.passed { background: var(--ok); }
  .bar.failed { background: var(--fail); }
  @keyframes grow { from { transform: scaleY(0); } }
</style>
