<script lang="ts">
  import type { AuthPreview } from '$lib/app/types'

  // What an authentication adds to a request, as an example: the lines it puts on the wire with the values as the form
  // holds them, and a sentence on anything else that happens. Go makes it (vm.PreviewAuth); this only draws it.
  let { preview }: { preview: AuthPreview | null | undefined } = $props()
</script>

{#if preview && (preview.lines.length || preview.note)}
  <div class="preview" role="group" aria-label="When sent">
    <span class="head">When sent</span>
    {#if preview.lines.length}<pre class="lines">{preview.lines.join('\n')}</pre>{/if}
    {#if preview.note}<p class="note">{preview.note}</p>{/if}
  </div>
{/if}

<style>
  .preview { display: flex; flex-direction: column; gap: var(--sp-1); margin-top: var(--sp-2); }
  .head { color: var(--muted); font-size: var(--fs-sm); }
  .lines { margin: 0; padding: var(--sp-1-5) var(--sp-2); background: var(--raised); border-radius: var(--r-md); font: var(--fs-sm) var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
  .note { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
</style>
