<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { HTMLButtonAttributes } from 'svelte/elements'

  // One button for every screen. secondary is the everyday one; primary is the main action of a page; go is the
  // Send-coloured "start something" action; ghost has no outline until hovered; danger is for what removes things.
  // loading shows a spinner and refuses clicks while keeping the label (the width does not jump); pressed is a
  // toggle's on state, announced as aria-pressed.
  // link is words in the accent colour with no box, for "+ Add", "Bulk edit" and an action inside a line of text.
  // stop is a solid red for what ends something live (a recording, the replayer) or throws away several things at once:
  // the faded red of danger is for the quiet "Delete…" beside a row, and was too easy to pass over there.
  // danger also works as a modifier (a ghost button that removes something); variant="danger" is the same thing on the secondary look.
  type Props = HTMLButtonAttributes & { variant?: 'secondary' | 'primary' | 'go' | 'ghost' | 'danger' | 'stop' | 'link'; danger?: boolean; small?: boolean; loading?: boolean; pressed?: boolean; /** The button element, for moving focus to it. */ el?: HTMLButtonElement; children: Snippet }
  let { variant = 'secondary', danger = false, small = false, loading = false, pressed, el = $bindable(), children, onclick, ...rest }: Props = $props()

  // A loading button stays focusable (aria-disabled, not disabled) so the keyboard focus is not dropped when "Save…" or
  // "Check drift" starts; the click guard is what refuses the click, and a submit button does not submit.
  // Before: loading set `disabled`, the browser moved focus to the page, and a keyboard user had to find their place again.
  function click(e: MouseEvent & { currentTarget: EventTarget & HTMLButtonElement }) {
    if (loading) {
      e.preventDefault()
      e.stopImmediatePropagation()
      return
    }
    onclick?.(e)
  }
</script>

<button bind:this={el} class={variant} class:key={variant !== 'ghost' && variant !== 'link'} class:key-accent={variant === 'primary'} class:key-send={variant === 'go'} class:danger={danger || variant === 'danger'} class:small class:loading class:pressed aria-busy={loading || undefined} aria-disabled={loading || undefined} aria-pressed={pressed} {...rest} onclick={click}>{#if loading}<span class="spin" aria-hidden="true"></span>{/if}{@render children()}</button>

<style>
  button { background: var(--raised); color: var(--text); border: 0; box-shadow: inset 0 0 0 1px var(--line); border-radius: var(--r-md); padding: 0 var(--sp-3); min-height: var(--ctl-h); font: inherit; font-weight: var(--fw-strong); white-space: nowrap; }
  button:hover:not(:disabled):not(.loading) { background: var(--raised-3); }
  button:disabled { opacity: var(--op-disabled); }
  /* An icon beside the label sat on the text's baseline and rode high. It is now centred on the capitals: the middle of the
     x-height, lifted a little, which measured within a pixel of the letters at 13px (Connections, Add outcome). */
  button :global(svg.ic) { vertical-align: middle; position: relative; top: -0.15em; }
  .spin { display: inline-block; width: 0.9em; height: 0.9em; margin-right: var(--sp-1-5); vertical-align: -0.12em; border: 2px solid currentColor; border-right-color: transparent; border-radius: 50%; animation: spin 0.7s linear infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  .loading { opacity: var(--op-busy); cursor: progress; }
  .pressed { background: var(--tint-sel); box-shadow: inset 0 0 0 1px var(--accent); }
  .small { min-height: var(--ctl-h-sm); padding: 0 var(--sp-2-5); }
  .primary:not(:disabled) { background: var(--primary-fill); color: var(--on-primary); font-weight: var(--fw-strong); box-shadow: inset 0 1px 0 var(--shine); }
  /* As specific as the plain button's hover above, and after it: with less, a filled button turned grey under the pointer. */
  .primary:not(:disabled):not(.loading):hover { background: var(--primary-fill); }
  .go:not(:disabled) { background: var(--send-fill); color: var(--on-send); font-weight: var(--fw-strong); box-shadow: var(--send-edge); }
  .go:not(:disabled):not(.loading):hover { background: var(--send-fill); }
  .ghost { background: none; box-shadow: none; color: var(--muted); }
  .ghost:hover:not(:disabled) { color: var(--text); background: var(--tint-hover); }
  .link { background: none; box-shadow: none; color: var(--accent); padding: var(--sp-0-5) 0; min-height: 0; font-weight: inherit; text-align: left; }
  .link:hover:not(:disabled) { background: none; text-decoration: underline; }
  .stop:not(:disabled) { background: var(--stop-fill); color: var(--on-stop); font-weight: var(--fw-strong); box-shadow: inset 0 1px 0 var(--shine); }
  .stop:not(:disabled):not(.loading):hover { background: color-mix(in srgb, var(--stop-fill) 85%, black); }
  .danger { color: var(--fail-text); }
  .danger:hover:not(:disabled) { background: var(--fail-t); }
</style>
