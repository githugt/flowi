<script lang="ts">
  // The place of a list or a panel that is on its way: bars of different lengths where the rows will be, so the
  // content does not jump in when it arrives and the area is not a blank (or a false "nothing here") meanwhile.
  // Use it for a content area that will hold structured content; a short wait of unknown length (a button, a line
  // of text) is a spinner or a busy line instead. It shows itself only after a short wait, so a load that is quick
  // never flashes it, and a soft light travels along the bars while it waits, as the mockup's skeleton does (it moves
  // by transform, on a layer of its own, and under reduced motion app.css runs it once and at once: the bars hold still).
  // Before: it did not shimmer ("only live things loop"), so a long wait looked like a frozen page.
  let { rows = 4, label = 'Loading' }: { rows?: number; /** What a screen reader hears while it waits. */ label?: string } = $props()
</script>

<div class="skeleton" role="status" aria-busy="true" aria-label={label}>
  {#each { length: rows } as _, i (i)}<i></i>{/each}
</div>

<style>
  .skeleton { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-2) 0; animation: skeletonin var(--t-base) var(--ease-out) var(--t-slow) both; }
  .skeleton i { position: relative; overflow: hidden; display: block; height: var(--sp-3); border-radius: var(--r-sm); background: color-mix(in srgb, var(--muted) 16%, transparent); }
  .skeleton i::after { content: ''; position: absolute; inset: 0; background: linear-gradient(90deg, transparent, color-mix(in srgb, var(--text) 10%, transparent), transparent); transform: translateX(-100%); animation: shimmer var(--t-shimmer) linear infinite; }
  .skeleton i:nth-child(4n + 1) { width: 62%; }
  .skeleton i:nth-child(4n + 2) { width: 88%; }
  .skeleton i:nth-child(4n + 3) { width: 46%; }
  .skeleton i:nth-child(4n) { width: 74%; }
  @keyframes skeletonin { from { opacity: 0; } }
  @keyframes shimmer { to { transform: translateX(100%); } }
</style>
