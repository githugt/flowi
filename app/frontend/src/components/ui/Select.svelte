<script lang="ts">
  import type { Snippet } from 'svelte'

  // A native select with the app's one look: the field edge, the chevron (app.css) and the control height, so a select
  // sits level with the buttons and inputs beside it. The options go between the tags, as in HTML, and the platform's
  // own list opens, keyboard and screen reader included.
  // `bind:value` for a select that owns a value; `onchange` (it gets the event, so `e.currentTarget.value` is the new
  // value) for one whose value is worked out or that does something when it changes.
  // `tone="raised"` is for a select that stands among buttons in a bar (it is filled like them), `size="sm"` for a dense
  // row, `fill` for one that takes the room it is given.
  // Before: 27 files each wrote their own select rule (padding of 3, 4 and 5 px, three heights, five focus colours).
  let {
    value = $bindable(),
    onchange,
    label,
    title,
    id,
    disabled = false,
    size = 'md',
    tone = 'field',
    fill = false,
    children,
  }: {
    value?: unknown
    onchange?: (e: Event & { currentTarget: HTMLSelectElement }) => void
    /** The name for a screen reader, when no <label> points at the select. */
    label?: string
    title?: string
    id?: string
    disabled?: boolean
    size?: 'md' | 'sm'
    tone?: 'field' | 'raised'
    fill?: boolean
    children?: Snippet
  } = $props()
</script>

<!-- The chevron is a mask in the muted colour, drawn on the wrapper: the select itself keeps its own background. -->
<span class={['sel', fill && 'fill']} class:off={disabled}>
  <select bind:value {id} {title} {disabled} aria-label={label} class={[size, tone, fill && 'fill']} onchange={(e) => onchange?.(e)}>
    {@render children?.()}
  </select>
</span>

<style>
  .sel { position: relative; display: inline-flex; min-width: 0; }
  .sel.fill { flex: 1; width: 100%; }
  .sel::after { content: ''; position: absolute; right: var(--sp-2); top: 50%; width: 10px; height: 6px; margin-top: calc(var(--sp-1) * -1); background: var(--muted); pointer-events: none; -webkit-mask: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 10 6'%3E%3Cpath d='M1 1l4 4 4-4' fill='none' stroke='black' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E") center / contain no-repeat; mask: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 10 6'%3E%3Cpath d='M1 1l4 4 4-4' fill='none' stroke='black' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E") center / contain no-repeat; }
  .sel.off::after { opacity: var(--op-disabled-field); }
  /* The select fills its wrapper, which carries the chevron: a wrapper stretched by its parent (a form column) would
     otherwise draw the chevron far right of a narrow select. */
  select { flex: 1; min-width: 0; min-height: var(--ctl-h); }
  .sm { min-height: 0; height: var(--ctl-h-sm); padding-block: 0; font-size: var(--fs-sm); }
  .raised { background-color: var(--raised); border: 0; box-shadow: inset 0 0 0 1px var(--line); font-weight: var(--fw-strong); }
  .raised:hover:not(:disabled) { background-color: var(--raised-3); }
  .fill { flex: 1; min-width: 0; width: 100%; }
</style>
