<script lang="ts">
  import { barHeights, type RunBar } from '$lib/run/runbars'
  import { tabKeyTarget } from '$lib/keys/tabkeys'
  import type { HistoryRow } from '$lib/app/types'

  // "Past runs": a bar for each of the flow's latest runs, oldest to newest. A bar's height is how long the run took, and
  // how it ended is a shape as well as a colour (a solid bar with a tick for a pass, a hatched one with a cross for a
  // failure, a dashed outline with a question mark for a run that neither passed nor failed), with the time under it. Picking one draws that run's steps and timing on the flow; picking it again goes
  // back to the latest. One tab stop: the arrow keys move along the strip and Enter or Space picks.
  // Before: the past runs could only be read in the footer's Runs tab, not from the flow they belong to.
  let { runs, shown, onpick }: { runs: HistoryRow[]; shown: string | null; onpick: (id: string) => void } = $props()

  // The runs of the flow itself (not a part of it or a check), oldest first, at most the latest dozen.
  const MOST = 12
  const bars = $derived(runs.filter((r) => r.counted !== false).slice(0, MOST).reverse())
  const sized = $derived(barHeights(bars.map((r): RunBar => ({ status: r.status, failed: r.failed, ms: r.ms, took: r.took }))))
  const newest = $derived(bars.length ? bars[bars.length - 1].id : '')
  const current = $derived(shown ?? newest)
  const caption = $derived(bars.find((r) => r.id === current)?.title ?? '')
  // The tab stop sits on the picked bar, else the newest.
  let focused = $state('')
  const stop = $derived(bars.some((r) => r.id === focused) ? focused : current)
  let strip = $state<HTMLElement>()

  // Which bars have their time under them: the picked run, and each end while it is far enough from it for the two times
  // not to print over each other. Every bar says its own in its title.
  const APART = 3
  const currentAt = $derived(bars.findIndex((r) => r.id === current))
  const labelled = (i: number) => i === currentAt || ((i === 0 || i === bars.length - 1) && Math.abs(i - currentAt) >= APART)

  function keys(e: KeyboardEvent, i: number) {
    const to = tabKeyTarget(e.key, i, bars.length)
    if (to === null) return
    e.preventDefault()
    focused = bars[to].id
    strip?.querySelector<HTMLElement>(`[data-run="${CSS.escape(bars[to].id)}"]`)?.focus()
  }
</script>

{#if bars.length}
  <section class="past" aria-label="Past runs">
    <div class="line">
      <span class="caption" role="status" aria-live="polite">{shown ? caption : `Showing the latest run${caption ? `: ${caption}` : ''}`}</span>
    </div>
    <div class="strip" role="group" aria-label="Past runs, oldest first" bind:this={strip}>
      {#each bars as r, i (r.id)}
        <button
          type="button"
          class="run"
          class:failed={r.failed}
          class:unsettled={r.unsettled}
          class:on={r.id === current}
          data-run={r.id}
          tabindex={r.id === stop ? 0 : -1}
          aria-pressed={r.id === current}
          aria-label={r.title}
          title={r.title}
          onclick={() => onpick(r.id)}
          onkeydown={(e) => keys(e, i)}
        >
          <span class="mark" aria-hidden="true">{r.failed ? '✕' : r.unsettled ? '?' : '✓'}</span>
          <span class="bar" style:height="{Math.round(sized[i] * 100)}%"></span>
          <span class="time" class:end={i === bars.length - 1} class:first={i === 0} aria-hidden="true">{labelled(i) ? r.short || r.clock : ''}</span>
        </button>
      {/each}
    </div>
  </section>
{/if}

<style>
  .past { flex: none; display: flex; flex-direction: column; gap: var(--sp-1); padding: var(--sp-1-5) var(--sp-3) var(--sp-1-5); border-top: 1px solid var(--line); }
  .line { display: flex; align-items: baseline; gap: var(--sp-2-5); font-size: var(--fs-sm); }
  .caption { color: var(--muted); }
  .strip { overflow-x: auto; display: flex; align-items: flex-end; gap: var(--sp-1-5); height: 64px; }
  .run { flex: 0 1 36px; min-width: 18px; height: 100%; display: grid; grid-template-rows: auto 1fr; justify-items: center; position: relative; align-items: end; gap: var(--sp-0-5); padding: 0 0 1.4em; background: none; border: 0; border-radius: var(--r-sm); color: var(--muted); font: inherit; font-size: var(--fs-sm); }
  .run:hover { color: var(--text); }
  .mark { line-height: 1; color: var(--ok); }
  .failed .mark { color: var(--fail-text); }
  .bar { width: 100%; min-height: 3px; border-radius: var(--r-sm) var(--r-sm) 0 0; background: var(--ok); opacity: 0.7; align-self: end; }
  /* A failure is hatched as well as red, so the strip reads in one colour. */
  .failed .bar { background: repeating-linear-gradient(135deg, var(--fail) 0 3px, color-mix(in srgb, var(--fail) 35%, transparent) 3px 6px); opacity: 1; }
  /* Neither a pass nor a failure: an empty, dashed bar, so it never reads as green. */
  .unsettled .mark { color: var(--warn-text); }
  .unsettled .bar { background: color-mix(in srgb, var(--warn) 16%, transparent); border: 1px dashed var(--warn-text); opacity: 1; }
  .run:hover .bar, .on .bar { opacity: 1; }
  .on { color: var(--text); }
  .on .bar { outline: 2px solid var(--text); outline-offset: 1px; }
  /* The time may be wider than its bar, so it is laid over the strip and does not stretch the bar. It is centred on the
     bar, and the ends grow inward so nothing is cut off. */
  .time { position: absolute; bottom: 0; left: 50%; transform: translateX(-50%); line-height: 1.4; white-space: nowrap; }
  .time.first { left: 0; transform: none; }
  .time.end { left: auto; right: 0; transform: none; }
</style>
