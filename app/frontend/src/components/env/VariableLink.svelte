<script lang="ts">
  import type { Snippet } from 'svelte'
  import Button from '../ui/Button.svelte'
  import VariableCard from './VariableCard.svelte'

  // A variable's name or value that opens its card (VariableCard) under it: the one way every place that shows a
  // {{variable}} says what it is, what it is in each environment and how to set it. `style` tints it; `node` is the
  // request being edited, which lets the card offer the requests that could return a missing value.
  let { expr, node = '', label, style = '', onchanged, children }: { expr: string; node?: string; label: string; style?: string; onchanged?: () => void; children: Snippet } = $props()

  let at = $state<{ x: number; y: number } | null>(null)
</script>

<span class="vl"><Button variant="link" {style} aria-haspopup="dialog" aria-expanded={at !== null} aria-label={label} onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); at = { x: r.left, y: r.bottom } }}>{@render children()}</Button></span>
{#if at}<VariableCard {expr} {node} {at} onclose={() => (at = null)} {onchanged} />{/if}

<style>
  /* The chip of the mockup: the edge turns accent and it lifts a pixel under the pointer or the keyboard, and stays so while its card is open. */
  .vl { display: inline-block; }
  .vl :global(button) { transition: border-color var(--t-fast) var(--ease-out), transform var(--t-fast) var(--ease-out); }
  .vl :global(button:hover:not(:disabled)), .vl :global(button:focus-visible), .vl :global(button[aria-expanded='true']) { border-color: var(--accent) !important; transform: translateY(-1px); text-decoration: none; }
</style>
