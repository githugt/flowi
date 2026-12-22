<script lang="ts">
  import { veil } from '$lib/ui/motion'
  import type { Snippet } from 'svelte'
  import { modal as trap } from '$lib/ui/modal'
  import { portal } from '$lib/ui/portal'

  // A small panel that opens at a point (where something was clicked), over a transparent layer: a press anywhere
  // outside closes it, Escape closes it from inside. It stays on screen: x and y are where it opens, `height` is
  // about how tall it gets, and it is moved up and left only as far as needed to keep that much inside the window.
  // `above` opens it over the point (a bar at the foot of a screen) and `end` puts its right edge on x (a button at the
  // end of a field). `tone="data"` gives it the data colour as its edge. Named for a screen reader, Tab kept inside, focus returned on close (lib/ui/modal), like Modal.
  // `modeless` is for a panel that is read while the person works behind it (the expression help beside a field): no layer, so
  // a press elsewhere leaves it open and the page stays usable, no focus trap and no dialog-open mark (the window's keys keep
  // working), and Escape closes it from anywhere in the window unless something there already took the key.
  // Before: three screens (the step picker, a Route's test, an input or output of the flow) each wrote the layer,
  // the box, the clamp to the window edge, and two z-index numbers.
  let {
    x,
    y,
    label,
    onclose,
    width = 360,
    height = 300,
    maxHeight,
    tone = '',
    above = false,
    end = false,
    flush = false,
    modeless = false,
    children,
  }: { x: number; y: number; label: string; onclose: () => void; width?: number; height?: number; maxHeight?: string; tone?: '' | 'data'; above?: boolean; end?: boolean; flush?: boolean; modeless?: boolean; children: Snippet } = $props()

  // Room kept between the box and the window edge.
  const EDGE = 20
  const left = $derived(Math.max(EDGE / 2, Math.min(end ? x - width : x, window.innerWidth - width - EDGE)))
  // The box is placed by how tall it really is once drawn (`height` is only the guess for the first frame), so a long
  // one is moved up until it fits instead of running off the foot of the window.
  let drawn = $state(0)
  const top = $derived(Math.max(EDGE / 2, Math.min(y + 8, window.innerHeight - (drawn || height) - EDGE / 2)))
  const room = `calc(100vh - ${EDGE}px)`
  // Opening upward is fixed to the bottom edge, so it grows away from the button whatever its height turns out to be.
  const bottom = $derived(Math.max(EDGE / 2, window.innerHeight - y + 8))
  // The dialog behaviour (focus trap, the mark that a dialog is open) is the modal action's; a modeless panel has none of it.
  // svelte-ignore state_referenced_locally
  const modal = (node: HTMLElement) => (modeless ? undefined : trap(node))
  const escape = (e: KeyboardEvent) => {
    if (modeless && e.key === 'Escape' && !e.defaultPrevented) {
      e.preventDefault()
      onclose()
    }
  }
</script>

<!-- Placed on <body>, not where it was opened: a panel that scrolls or clips around the trigger cannot cut it off. -->
<svelte:window onkeydown={escape} />

<div class="portal" use:portal>
  {#if !modeless}<div class="layer" role="presentation" onpointerdown={onclose} out:veil|global></div>{/if}
  <div class="popover pop-in" class:data={tone === 'data'} class:flush out:veil|global bind:offsetHeight={drawn} style:left="{left}px" style:top={above ? undefined : `${top}px`} style:bottom={above ? `${bottom}px` : undefined} style:width="{width}px" style:max-height={maxHeight ? `min(${maxHeight}, ${room})` : room} use:modal role="dialog" aria-label={label} tabindex="-1"
    onkeydown={(e) => { if (e.key === 'Escape' && !e.defaultPrevented) { e.preventDefault(); onclose() } }}>
    {@render children()}
  </div>
</div>

<style>
  .portal { display: contents; }
  .layer { position: fixed; inset: 0; z-index: var(--z-popup); }
  .popover { position: fixed; z-index: calc(var(--z-popup) + 1); box-sizing: border-box; display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3); background: var(--raised); border: 1px solid var(--line); border-radius: var(--r-xl); box-shadow: var(--shadow); overflow: auto; }
  /* `flush`: no padding or gap, for a panel whose rows and header pad themselves and run edge to edge (the Activity list). */
  .popover.flush { gap: 0; padding: 0; background: var(--panel); border-color: var(--line-strong); border-radius: var(--r-lg); }
  /* A panel about the flow's data wires has the data colour for its edge (after flush, so a flush panel keeps it too). */
  .popover.data { border-color: var(--data); }
</style>
