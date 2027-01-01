<script lang="ts">
  // A list of rows to peek into (Peek.svelte) on a rail: the lit length of the rail follows the row you are on.
  import { setContext, type Snippet } from 'svelte'
  import { SvelteSet } from 'svelte/reactivity'
  import { litrail } from '$lib/ui/motion'
  import { PEEKS, type Peeks } from './peeks'

  interface Props {
    label?: string
    /** Told when the pointer starts and stops reading a row, so a live list can hold still meanwhile. */
    onreading?: (reading: boolean) => void
    children: Snippet
  }
  let { label, onreading, children }: Props = $props()

  let hovered = $state.raw<symbol | null>(null)
  const pinned = new SvelteSet<symbol>()
  function hover(id: symbol | null) {
    if (id === hovered) return
    hovered = id
    onreading?.(id !== null)
  }
  setContext<Peeks>(PEEKS, {
    get hovered() {
      return hovered
    },
    pinned,
    hover,
  })
</script>

<div class="peeks" role={label ? 'group' : undefined} aria-label={label} use:litrail onpointerleave={() => hover(null)}>{@render children()}</div>

<style>
  .peeks { position: relative; padding-left: var(--sp-6); }
  .peeks::before, .peeks::after { content: ''; position: absolute; left: var(--sp-2); width: 2px; border-radius: var(--r-pill); }
  .peeks::before { top: var(--sp-2); bottom: var(--sp-2); background: var(--line); }
  .peeks::after { top: 0; height: var(--lit-h, 0px); transform: translateY(var(--lit-top, 0px)); opacity: var(--lit-on, 0); background: var(--accent); transition: transform var(--t-base) var(--ease-out), height var(--t-base) var(--ease-out), opacity var(--t-fast) var(--ease-out); }
</style>
