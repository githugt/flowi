<script lang="ts">
  // One row of a PeekList: a line that opens in place to show more, under a resting pointer to read it and on a click to
  // keep it open. While one is kept open, the pointer opens no other. A row that arrives while its list is on screen slides
  // in, tints once and sends a ring from its dot, so a new value is seen without being looked for.
  import { getContext, onDestroy, untrack, type Snippet } from 'svelte'
  import { arrived, dwell, row } from '$lib/ui/motion'
  import { PEEKS, type Peeks } from './peeks'

  interface Props {
    open?: boolean
    tone?: 'ok' | 'bad' | 'warn' | ''
    fresh?: boolean
    label?: string
    ontoggle: () => void
    /** The line; told whether the row is showing. */
    head: Snippet<[boolean]>
    /** The row is about to show under the pointer: read what its body needs. */
    onshow?: () => void
    /** Controls that stay beside the line whether it is open or not. */
    side?: Snippet
    /** What the row shows when open; a row without it does not open, and `ontoggle` is its plain click. */
    children?: Snippet
  }
  let { open = false, tone = '', fresh = false, label, ontoggle, head, onshow, side, children }: Props = $props()

  const list = getContext<Peeks>(PEEKS)
  const me = Symbol()
  const shown = $derived(open || (list.hovered === me && list.pinned.size === 0))
  // Which rows are kept open is the parent's to say; the list only needs to know that one is.
  $effect(() => {
    if (!open) return
    untrack(() => list.pinned.add(me))
    return () => untrack(() => list.pinned.delete(me))
  })
  onDestroy(() => {
    if (list.hovered === me) list.hover(null)
  })
  function rest() {
    if (list.hovered !== me && list.pinned.size === 0) onshow?.()
    list.hover(me)
  }
  function click() {
    if (open) list.hover(null) // letting go closes it, though the pointer is still on it
    ontoggle()
  }
</script>

<div class="peek {tone}" data-row data-open={shown ? '' : undefined} use:dwell={rest} use:arrived={{ quiet: !fresh }} in:row|global={{ quiet: !fresh }}>
  <i class="pdot pingmark" aria-hidden="true"></i>
  <div class="line">
    <button type="button" class="head" aria-expanded={children ? shown : undefined} aria-label={label} onclick={click}>{@render head(shown)}</button>
    {#if side}<span class="side">{@render side()}</span>{/if}
  </div>
  {#if shown && children}<div class="body" transition:row>{@render children()}</div>{/if}
</div>

<style>
  .peek { position: relative; border-radius: var(--r-md); transition: background-color var(--t-fast) var(--ease-out); --dot: var(--muted); }
  .peek.ok { --dot: var(--ok); }
  .peek.bad { --dot: var(--fail); }
  .peek.warn { --dot: var(--warn); }
  .peek:hover { background: var(--tint-hover); }
  .peek[data-open] { background: var(--tint-hover); }
  /* The dot sits on the list's rail; the open row's dot gets a ring of the accent. */
  .pdot { position: absolute; left: calc(var(--sp-6) * -1 + var(--sp-2) - 3px); top: calc(var(--row-h-lg) / 2 - 4px); z-index: 1; width: 8px; height: 8px; border-radius: 50%; color: var(--dot); background: var(--dot); box-shadow: 0 0 0 3px var(--panel); transition: box-shadow var(--t-base) var(--ease-out), transform var(--t-base) var(--ease-out); }
  .peek[data-open] .pdot { box-shadow: 0 0 0 2px var(--panel), 0 0 0 4px var(--accent); }
  .peek:hover .pdot { transform: scale(1.25); }
  .line { display: flex; align-items: center; gap: var(--sp-2); }
  .head { all: unset; box-sizing: border-box; flex: 1; min-width: 0; display: flex; align-items: center; gap: var(--sp-3); min-height: var(--row-h-lg); padding: var(--sp-0-5) var(--sp-2-5); border-radius: var(--r-md); cursor: pointer; }
  .head:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .side { display: flex; align-items: center; gap: var(--sp-1-5); padding-right: var(--sp-2); }
  .body { padding: 0 var(--sp-2-5) var(--sp-2-5); user-select: text; -webkit-user-select: text; }
</style>
