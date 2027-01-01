<script lang="ts">
  import type { Snippet } from 'svelte'

  // The page of a screen opened in a tab (Secrets, Trash, Settings…): it fills the tab, scrolls by itself, and keeps
  // its text to a readable width, with the same space around it on every screen.
  // Before: ten screens each wrote `.page` with the same padding and their own max-width of 760, 820 or 860 px.
  let {
    width = 820,
    column = false,
    title = '',
    sub = '',
    actions,
    children,
  }: {
    /** The widest the content gets, in px; null for the whole tab. */
    width?: number | null
    /** The content is one column with a gap between its blocks. */
    column?: boolean
    /** The page's name, with a line saying what it is for and the page's buttons beside it. */
    title?: string
    sub?: string
    actions?: Snippet
    children: Snippet
  } = $props()
</script>

<!-- The scroller is the whole tab, so its scrollbar sits at the window's edge; the width limit is on the wrapper inside. -->
<div class="page">
  <div class="inner" class:column style:max-width={width === null ? undefined : `${width}px`}>
    {#if title}
      <header class="head">
        <div class="words">
          <h2>{title}</h2>
          {#if sub}<p>{sub}</p>{/if}
        </div>
        {#if actions}<div class="actions">{@render actions()}</div>{/if}
      </header>
    {/if}
    {@render children()}
  </div>
</div>

<style>
  .page { position: absolute; inset: 0; overflow: auto; padding: calc(var(--sp-6) + var(--sp-1)) var(--sp-8) calc(var(--sp-8) + var(--sp-6)); }
  .inner { min-width: 0; }
  .column { display: flex; flex-direction: column; gap: var(--sp-2-5); }
  .head { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: var(--sp-3); margin-bottom: var(--sp-4); }
  .words { flex: 1; min-width: 240px; }
  h2 { margin: 0; }
  p { margin: var(--sp-1) 0 0; color: var(--muted); font-size: var(--fs-sm); }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); }
</style>
