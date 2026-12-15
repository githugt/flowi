<script lang="ts">
  import Icon from './Icon.svelte'
  import { splitMark } from '$lib/format/glyphs'

  // A text that may begin with ✓ ✗ ✕ or ⚠, with the mark drawn as an Icon and not as the font's glyph (a ⚠ may come out as a
  // colour emoji, a ✓ is a different weight in every typeface). Without a leading mark the text is shown as it is. The
  // icon is decoration: the words (or the title the parent gives) carry the meaning.
  let { g, size = 'xs' }: { g: string | number; size?: 'xs' | 'sm' | 'md' } = $props()
  const parts = $derived(splitMark(String(g)))
</script>

{#if parts.icon}<span class="mark"><Icon name={parts.icon} {size} /></span>{#if parts.rest}&nbsp;{parts.rest}{/if}{:else}{String(g)}{/if}

<style>
  .mark { display: inline-flex; vertical-align: -0.12em; }
</style>
