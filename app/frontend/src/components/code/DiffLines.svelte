<script lang="ts">
  import type { DiffLine } from '$lib/run/runinspect'
  import { highlightLine } from '$lib/run/linehl'

  // Lines of two runs laid over each other: a line only the later run has is green with a +, one only the earlier run
  // had is red with a -, and the rest is shown as it is. The Runs tab and the run dock both draw their diffs with it.
  // `flush` is the Changes review's look: no well of its own, the tinted lines run edge to edge in a hairline frame.
  // `rail` is the run inspector's: a 3 px bar at the left of a changed line in its colour, and a removed line struck
  // through. `syntax` colours the keys, strings and numbers of JSON.
  let { lines, label, maxHeight = 260, flush = false, rail = false, syntax = false }: { lines: DiffLine[]; label: string; maxHeight?: number; flush?: boolean; rail?: boolean; syntax?: boolean } = $props()
</script>

<pre class:flush class:rail aria-label={label} style:max-height="{maxHeight}px">{#each lines as l}<span class={l.kind}>{l.kind === 'add' ? '+ ' : l.kind === 'del' ? '- ' : '  '}{#if syntax}{#each highlightLine(l.text) as p}{#if p.c}<i class={p.c}>{p.t}</i>{:else}{p.t}{/if}{/each}{:else}{l.text}{/if}
</span>{/each}</pre>

<style>
  pre { margin: 0 0 var(--sp-1-5); padding: var(--sp-1-5) var(--sp-2); background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md); font: var(--fs-sm) var(--mono); overflow: auto; -webkit-user-select: text; user-select: text; }
  span { display: block; white-space: pre; }
  .add { background: color-mix(in srgb, var(--ok) 18%, transparent); }
  .del { background: color-mix(in srgb, var(--fail) 18%, transparent); }
  pre.flush { padding: 0; background: none; font: var(--fs-sm)/1.6 var(--mono); margin: 0; }
  .flush span { padding: 0 var(--sp-2-5); }
  .flush .add { background: var(--ok-t); }
  .flush .del { background: var(--fail-t); }
  /* The run inspector's lines: no frame, a bar at the left, the removed line struck through. */
  pre.rail { padding: 0; background: none; border: 0; border-radius: 0; font: var(--fs-sm)/1.6 var(--mono); }
  .rail span { padding: 0 var(--sp-2); border-left: 3px solid transparent; }
  .rail .add { background: color-mix(in srgb, var(--ok) 14%, transparent); border-left-color: var(--ok); }
  .rail .del { background: color-mix(in srgb, var(--fail) 14%, transparent); border-left-color: var(--fail); text-decoration: line-through; text-decoration-color: color-mix(in srgb, var(--fail) 50%, transparent); }
  i { font-style: normal; }
  i.k { color: var(--syn-key); }
  i.s { color: var(--syn-string); }
  i.n { color: var(--syn-number); }
  i.a { color: var(--syn-atom); }
  i.b { font-weight: var(--fw-bold); }
</style>
