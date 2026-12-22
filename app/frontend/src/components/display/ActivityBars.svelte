<script lang="ts">
  // What was done lately, one bar each, oldest to newest. All one height, so it reads as a run of results: its colour
  // says how each went, and what it was is on hover.
  interface Mark {
    id: string
    level: string
    title: string
  }
  let { marks, label }: { marks: Mark[]; label: string } = $props()
</script>

<span class="bars" role="img" aria-label={label}>
  {#each marks as m (m.id)}<i class={m.level} title={m.title}></i>{/each}
</span>

<style>
  .bars { display: inline-flex; flex: none; gap: var(--sp-0-5); height: var(--sp-4); }
  i { width: var(--sp-1); border-radius: var(--r-sm); background: var(--ok); opacity: 0.7; transform-origin: bottom; animation: grow-y var(--t-slow) var(--ease-out); transition: opacity var(--t-fast) var(--ease-out); }
  i.warn { background: var(--warn); }
  i.fail { background: var(--fail); opacity: 1; }
  i:hover { opacity: 1; }
</style>
