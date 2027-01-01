<script lang="ts">
  import type { Snippet } from 'svelte'
  import Icon from './Icon.svelte'

  // A tinted pill: a state or a kind, said in words as well as in colour (toolkit.css `.chip`).
  let { tone = 'var(--muted)', icon = '', title = undefined, children }: { tone?: string; icon?: string; title?: string; children: Snippet } = $props()
</script>

<span class="chip" style:--c={tone} {title}>{#if icon}<Icon name={icon} size="xs" />{/if}{@render children()}</span>
