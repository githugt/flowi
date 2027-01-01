<script lang="ts">
  import type { Snippet } from 'svelte'

  // The page of a tool screen (Schedules, Destinations, Ledger…): its colour glows in the top corner, then the title
  // with what it is for, the actions of the page, and the content. Its look is toolkit.css, under .tk.
  let {
    title,
    sub = '',
    tone,
    actions,
    children,
  }: {
    title: string
    sub?: string
    /** The screen's own colour, a theme token such as var(--c-sky). */
    tone: string
    actions?: Snippet
    children: Snippet
  } = $props()
</script>

<div class="page tk scroller" style:--tool={tone}>
  <div class="stage">
    <header class="mhead">
      <div>
        <h2>{title}</h2>
        {#if sub}<p>{sub}</p>{/if}
      </div>
      {#if actions}<div class="row wrap">{@render actions()}</div>{/if}
    </header>
    {@render children()}
  </div>
</div>

<style>
  .scroller { position: absolute; inset: 0; overflow: auto; container-type: inline-size; background: radial-gradient(900px 260px at 15% 0, color-mix(in srgb, var(--tool) 16%, transparent), transparent 70%); }
  .stage { box-sizing: border-box; display: flex; flex-direction: column; gap: calc(var(--sp-3) + var(--sp-0-5)); max-width: 1180px; margin: 0 auto; padding: var(--sp-6) calc(var(--sp-6) + var(--sp-1)) calc(var(--sp-6) + var(--sp-1)); }
</style>
