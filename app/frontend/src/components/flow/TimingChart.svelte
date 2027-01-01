<script lang="ts">
  import Button from '../ui/Button.svelte'
  import { timelineRows, runLength } from '$lib/run/timeline'
  import type { TimelineBar } from '$lib/app/types'

  // One bar for each step of the run on show, placed by when the step started, with its time in milliseconds. A step that
  // ran side by side with another sits in its own row, so what was slow and what waited for what can be seen at a glance.
  // Pointing at a name selects the step on the canvas. Before: the waterfall was a panel to be opened from a menu.
  let { bars, onselect }: { bars: TimelineBar[]; onselect: (step: string) => void } = $props()

  const rows = $derived(timelineRows(bars))
  const total = $derived(runLength(bars))
  const ms = (b: TimelineBar) => `${Math.round(b.endMs - b.startMs)} ms`
  const byStep = $derived(new Map(bars.map((b) => [b.step, b])))
</script>

{#if rows.length > 1}
  <section class="timing" aria-label="Timing of each step">
    <ul>
      {#each rows as r (r.step)}
        {@const b = byStep.get(r.step)}
        <li>
          <span class="name"><Button variant="link" small title="Show {r.step} on the canvas" onclick={() => onselect(r.step)}>{r.step}</Button></span>
          <span class="track" aria-hidden="true"><span class="bar {r.status}" style:left="{r.left}%" style:width="{r.width}%"></span></span>
          <span class="ms">{b ? ms(b) : r.duration}</span>
        </li>
      {/each}
    </ul>
    <p class="total muted">{Math.round(total)} ms in all</p>
  </section>
{/if}

<style>
  .timing { flex: none; max-height: 132px; overflow: auto; padding: var(--sp-1-5) var(--sp-3); border-top: 1px solid var(--line); }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: var(--sp-0-5); }
  li { display: grid; grid-template-columns: 120px minmax(0, 1fr) 64px; align-items: center; gap: var(--sp-2); font-size: var(--fs-sm); }
  .name { justify-self: start; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .track { position: relative; height: 10px; border-radius: var(--r-sm); background: color-mix(in srgb, var(--muted) 12%, transparent); }
  .bar { position: absolute; top: 0; bottom: 0; border-radius: var(--r-sm); background: var(--muted); }
  .bar.passed { background: var(--ok); }
  .bar.failed, .bar.error, .bar.aborted { background: var(--fail); }
  .ms { text-align: right; font-family: var(--mono); color: var(--muted); }
  .total { margin: var(--sp-0-5) 0 0; text-align: right; font-size: var(--fs-sm); }
  .muted { color: var(--muted); }
</style>
