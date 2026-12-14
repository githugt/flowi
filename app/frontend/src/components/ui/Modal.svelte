<script lang="ts">
  import type { Snippet } from 'svelte'
  import { modal } from '$lib/ui/modal'
  import { scrimClose } from '$lib/ui/scrim'
  import { pop, veil } from '$lib/ui/motion'

  // One dialog for every screen: the dim layer, the box, the heading and a row of buttons. It names itself for a
  // screen reader, keeps Tab inside, gives focus back on the way out (lib/ui/modal), and closes on Escape or on a press
  // on the layer outside, unless the person changed a field in it (lib/ui/scrim).
  // Before: eighteen dialogs each wrote their own scrim, box, heading and buttons row, with widths of 420, 440, 480
  // and 520 px, three stacking levels chosen by hand, and no two agreeing on whether Escape closed them.
  //
  // title is the heading and the dialog's name (label, when the name should say something else). Put the content in
  // the body and the buttons in `actions`. onclose, when given, is what Escape and a press outside do; leave it out
  // for a dialog that must be answered with a button. onsubmit makes the box a form (Enter in a field submits it).
  // placement "top" with `bare` is the command palette's shape: near the top of the window, no heading (title is only
  // the name for a screen reader) and a tight box; `guard` false lets a press outside close it even after typing (its field is a
  // query, not a form); `badge` is something after the heading's words, such as a Hint.
  // layer: "modal" for a dialog; "above" for one opened from another dialog; "top" for one over everything.
  let {
    title,
    label,
    onclose,
    onsubmit,
    onkeydown,
    width = 420,
    maxHeight = '80vh',
    scroll = false,
    layer = 'modal',
    alert = false,
    describedby,
    placement = 'center',
    bare = false,
    frame = false,
    height,
    guard = true,
    badge,
    actions,
    children,
  }: {
    title: string
    label?: string
    onclose?: () => void
    onsubmit?: (e: SubmitEvent) => void
    onkeydown?: (e: KeyboardEvent) => void
    width?: number | string
    maxHeight?: string
    scroll?: boolean
    layer?: 'modal' | 'above' | 'top'
    alert?: boolean
    /** The id of the text that says what the dialog is about: a screen reader reads it after the name. */
    describedby?: string
    placement?: 'center' | 'top'
    bare?: boolean
    /** A framed workspace dialog (the chain builder's): no padding of its own, the page background, a stronger edge, a bigger radius and a shadow; the content brings its own header, columns and footer. */
    frame?: boolean
    height?: string
    guard?: boolean
    badge?: Snippet
    actions?: Snippet
    children: Snippet
  } = $props()

  const keys = (e: KeyboardEvent) => {
    onkeydown?.(e)
    if (e.key === 'Escape' && !e.defaultPrevented && onclose) {
      e.preventDefault()
      onclose()
    }
  }
  const submit = (e: SubmitEvent) => {
    e.preventDefault()
    onsubmit?.(e)
  }
</script>

<div class="scrim {layer}" class:high={placement === 'top'} role="presentation" out:veil|global use:modal use:scrimClose={{ onclose: () => onclose?.(), guard }}>
  <svelte:element this={onsubmit ? 'form' : 'div'} class="dialog" class:scroll class:bare class:frame role={alert ? 'alertdialog' : 'dialog'} aria-label={label ?? title} aria-describedby={describedby} tabindex="-1" out:pop|global style:width={typeof width === 'number' ? `${width}px` : width} style:max-height={maxHeight} style:height={height}
    onpointerdown={(e: PointerEvent) => e.stopPropagation()} onkeydown={keys} onsubmit={onsubmit ? submit : undefined}>
    {#if !bare}<h3>{title}{#if badge}{@render badge()}{/if}</h3>{/if}
    {@render children()}
    {#if actions}<div class="actions">{@render actions()}</div>{/if}
  </svelte:element>
</div>

<style>
  /* It opens as the mockup's dialogs do: the layer fades in and the box rises 5 px from 98% (the same curve as a popover, the
     base duration); it leaves quicker (lib/ui/motion pop and veil). Under reduced motion app.css makes both instant. */
  .scrim { position: fixed; inset: 0; background: var(--scrim); display: grid; place-items: center; z-index: var(--z-modal); animation: scrimin var(--t-base) var(--ease-out); }
  .scrim.high { place-items: start center; padding-top: 14vh; }
  .scrim.above { z-index: var(--z-modal-above); }
  .scrim.top { z-index: var(--z-top); }
  .dialog { animation: dialogin var(--t-base) var(--ease-out); max-width: calc(100vw - 32px); display: flex; flex-direction: column; gap: var(--sp-2-5); padding: var(--sp-4); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); outline: none; }
  .dialog.bare { gap: var(--sp-1-5); padding: var(--sp-2); box-shadow: var(--shadow); }
  .dialog.frame { box-sizing: border-box; gap: 0; padding: 0; background: var(--bg); border-color: var(--line-strong); border-radius: var(--r-xl); box-shadow: var(--shadow); overflow: hidden; }
  .dialog.scroll { overflow: auto; }
  @keyframes scrimin { from { opacity: 0; } }
  @keyframes dialogin { from { opacity: 0; transform: translateY(5px) scale(.98); } }
  h3 { margin: 0; }
  .dialog > :global(p) { margin: 0; }
  .actions { display: flex; justify-content: flex-end; gap: var(--sp-2); }
</style>
