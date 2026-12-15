<script lang="ts">
  // One choice out of a few that are all shown at once (Canvas or Code, All, Sent or Received), as joined buttons.
  // A radio group: one tab stop, the arrow keys move and choose. Not for tabs that switch a panel (Tabs), and not for
  // an on or off setting (Toggle).
  // Before: four hand-made copies, each with its own border, radius and selected colour; two had no radio roles.
  import { radiogroup } from '$lib/ui/radiogroup'

  export interface SegmentItem {
    id: string
    label: string
    title?: string
    disabled?: boolean
  }

  let {
    items,
    value,
    onpick,
    label,
    size = 'sm',
    pill = false,
    inset = false,
  }: {
    items: SegmentItem[]
    value: string
    onpick: (id: string) => void
    /** What the group chooses, said to a screen reader. */
    label: string
    size?: 'sm' | 'xs'
    /** A round track with one accent thumb that slides to the chosen side: for a mode of the whole window, not a filter. */
    pill?: boolean
    /** With pill: a sunken track and a raised thumb in the window's own colours, instead of a filled accent thumb. */
    inset?: boolean
  } = $props()
  const at = $derived(Math.max(0, items.findIndex((s) => s.id === value)))
</script>

<div class="seg {size}" class:pill class:inset role="radiogroup" use:radiogroup aria-label={label} style:--n={items.length} style:--at={at}>
  {#each items as s (s.id)}
    <button type="button" role="radio" aria-checked={value === s.id} class:on={value === s.id} disabled={s.disabled} title={s.title} onclick={() => onpick(s.id)}>{s.label}</button>
  {/each}
</div>

<style>
  .seg { display: inline-flex; flex: none; border: 1px solid var(--line); border-radius: var(--r-md); overflow: hidden; }
  button { background: none; border: 0; border-radius: 0; color: var(--muted); font: inherit; font-size: var(--fs-sm); padding: 0 var(--sp-2-5); cursor: pointer; }
  .sm button { height: var(--ctl-h-sm); }
  .xs button { height: 24px; font-size: var(--fs-sm); }
  button + button { border-left: 1px solid var(--line); }
  button:hover:not(:disabled):not(.on) { color: var(--text); background: var(--tint-hover); }
  button.on { background: var(--tint-sel); color: var(--text); }
  button:disabled { opacity: var(--op-disabled); cursor: default; }
  /* The pill: equal sides, and the thumb is one shape that moves (a transform, so no layout) instead of each side filling in. */
  .pill { position: relative; display: inline-grid; grid-auto-flow: column; grid-auto-columns: 1fr; padding: var(--pill-inset, var(--sp-1)); gap: 0; overflow: visible; border: 0; border-radius: var(--r-pill); background: var(--bg); box-shadow: inset 0 0 0 1px var(--line); }
  .pill::before { content: ''; position: absolute; top: var(--pill-gap, 3px); bottom: var(--pill-gap, 3px); left: var(--pill-gap, 3px); width: calc((100% - 2 * var(--pill-gap, 3px)) / var(--n)); border-radius: var(--r-pill); background: var(--accent); box-shadow: var(--shadow-soft); transform: translateX(calc(var(--at) * 100%)); transition: transform 0.22s cubic-bezier(0.3, 0.8, 0.3, 1); }
  /* A switch that has to be small sets --pill-h, --pill-px, --pill-inset and --pill-gap on a parent (the status bar's does).
     The height follows the type size only: the same in Simple and Advanced, so the switch does not jump under the pointer. */
  .pill button { position: relative; height: var(--pill-h, max(22px, calc(var(--font-size, 13px) * 1.7))); border-radius: var(--r-pill); padding: 0 var(--pill-px, calc(var(--sp-3) + var(--sp-0-5))); font-weight: var(--fw-strong); transition: color 0.2s; }
  .pill button + button { border-left: 0; }
  .pill button:hover:not(:disabled):not(.on) { background: none; }
  .pill button.on { background: none; color: var(--pill-on, var(--on-accent)); }
  /* Inset: the track is sunk into the frame and the thumb is a raised piece of it, so the switch is calm beside the tabs. */
  .pill.inset { --pill-on: var(--text); background: var(--sunk); border-radius: var(--r-lg); }
  .pill.inset::before { background: var(--raised-3); border-radius: var(--r-md); box-shadow: var(--shadow-soft), inset 0 0 0 1px var(--line); }
</style>
