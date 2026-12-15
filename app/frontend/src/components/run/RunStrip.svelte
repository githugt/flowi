<script lang="ts">
  // The last runs of a flow as a strip of bars, oldest to newest: a pass is a full bar, a failure a full bar in the fail
  // colour, and a cancelled run or one still going a short bar, so the pattern reads without the colours. The same strip
  // is on a schedule's row and in Home's list of schedules, so a flaky schedule looks the same in both.
  import { markLook, resultWord, stripPadding, stripSummary } from '$lib/run/schedulerow'

  let { marks }: { marks: { run: string; status: string; at: string }[] } = $props()
</script>

<!-- A run's own mark says how it ended and when, for the pointer; the whole strip says the pattern. -->
<span class="strip14" role="img" aria-label={stripSummary(marks)} title={stripSummary(marks)}>
  {#each stripPadding(marks) as p (p)}<i class="mark none"></i>{/each}
  {#each marks as m (m.run)}<i class="mark {markLook(m.status)}" title={`${resultWord(m.status)}, ${m.at}`}></i>{/each}
</span>

<style>
  .strip14 { display: inline-flex; align-items: flex-end; gap: var(--sp-0-5); height: 18px; vertical-align: middle; }
  .mark { flex: none; width: 5px; height: 16px; border-radius: var(--r-sm); background: var(--ok); opacity: 0.75; }
  .mark.bad { background: var(--fail); opacity: 1; }
  .mark.warn { height: 9px; background: var(--warn); opacity: 1; }
  .mark.muted { height: 9px; background: var(--muted); opacity: 0.5; }
  .mark.none { height: 6px; background: var(--muted); opacity: 0.35; }
</style>
