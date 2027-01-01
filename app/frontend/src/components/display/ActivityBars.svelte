<script lang="ts">
  // What was done lately, one bar each, oldest to newest. All one height, so it reads as a run of results: its colour
  // says how each went, and what it was is on hover and, as words, for a screen reader.
  // Before: the row was one image with one label, so each bar's words were on hover only.
  interface Mark {
    id: string
    level: string
    title: string
  }
  let { marks, label }: { marks: Mark[]; label: string } = $props()
</script>

<ul class="bars" aria-label={label}>
  {#each marks as m (m.id)}<li class={m.level} title={m.title}><span class="sr-only">{m.title}</span></li>{/each}
</ul>

<style>
  .bars { display: inline-flex; flex: none; gap: var(--sp-0-5); height: var(--sp-4); margin: 0; padding: 0; list-style: none; }
  li { width: var(--sp-1); border-radius: var(--r-sm); background: var(--ok); opacity: 0.7; transform-origin: bottom; animation: grow-y var(--t-slow) var(--ease-out); transition: opacity var(--t-fast) var(--ease-out); }
  li.warn { background: var(--warn); }
  li.fail { background: var(--fail); opacity: 1; }
  li:hover { opacity: 1; }
</style>
