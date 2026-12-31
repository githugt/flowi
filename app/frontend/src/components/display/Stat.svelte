<script lang="ts">
  // One big figure with what it counts (toolkit.css `.stat`).
  let { value, label, sub = '', tone = undefined }: { value: string | number; label: string; sub?: string; tone?: string } = $props()
</script>

<div class="stat" style:--c={tone}>
  <b>{value}</b>
  <span>{label}</span>
  {#if sub}<em>{sub}</em>{/if}
</div>
