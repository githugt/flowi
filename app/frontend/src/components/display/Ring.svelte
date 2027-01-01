<script lang="ts">
  // A share as a ring, with its figure inside (toolkit.css `.ring`).
  let { pct, tone, label, size = 76 }: { pct: number; tone: string; label: string; size?: number } = $props()
</script>

<span class="ring" style:--p={pct} style:--c={tone} style:width="{size}px" style:height="{size}px"><i>{label}</i></span>
