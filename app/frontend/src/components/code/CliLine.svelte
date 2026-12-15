<script lang="ts">
  // The command line that does what the form above it does, with a Copy button. Shown where a setup is tried, so it
  // can move to a script or CI.
  import CopyButton from '../ui/CopyButton.svelte'

  let { command }: { command: string } = $props()
</script>

<div class="cli">
  <span class="label">Same thing in a terminal or CI</span>
  <div class="row"><code>{command}</code><CopyButton small text={command} what="the command" /></div>
</div>

<style>
  .cli { display: flex; flex-direction: column; gap: var(--sp-1); margin: var(--sp-2) 0; }
  .label { color: var(--muted); font-size: var(--fs-sm); }
  .row { display: flex; align-items: center; gap: var(--sp-2); }
  code { flex: 1; min-width: 0; padding: var(--sp-1-5) var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--sunk); font: var(--fs-sm) var(--mono, ui-monospace, monospace); overflow-x: auto; white-space: nowrap; -webkit-user-select: text; user-select: text; }
</style>
