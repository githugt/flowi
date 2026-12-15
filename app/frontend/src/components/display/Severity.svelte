<script lang="ts">
  // How serious a problem is, drawn one way everywhere (the Problems panel, the hover card): a shape that differs for
  // each (● error, ▲ warning, ◆ note) in its colour, and the word for a screen reader, so the level is never carried by
  // the hue alone. `word` shows the word beside the shape.
  // Before: the Problems panel drew ● and ▲ by colour, the hover card drew the same alert icon for both, and a note
  // showed as a yellow warning in both.
  let { severity, word = false }: { severity: string; word?: boolean } = $props()
  const name = $derived(severity === 'error' ? 'Error' : severity === 'note' ? 'Note' : 'Warning')
  const shape = $derived(severity === 'error' ? '●' : severity === 'note' ? '◆' : '▲')
</script>

<span class="sev {severity === 'error' || severity === 'note' ? severity : 'warning'}"><span aria-hidden="true">{shape}</span><span class={word ? 'word' : 'sr-only'}>{name}</span></span>

<style>
  .sev { display: inline-flex; align-items: center; gap: var(--sp-1); flex: none; }
  .error { color: var(--fail-text); }
  .warning { color: var(--warn); }
  .note { color: var(--info); }
  .word { font-size: var(--fs-xs); font-weight: var(--fw-strong); }
</style>
