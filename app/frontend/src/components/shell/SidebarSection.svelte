<script lang="ts">
  import { row, tokenMs } from '$lib/ui/motion'
  // A section of the sidebar (Requests, Flows, Environments): a heading that folds it away, with how many rows it holds.
  // It stays as the person left it (lib/ui/foldstate), and `open` is how it starts the first time. The sections are one
  // scrolling list and their headings are pinned: those above the rows in view stay at the top and those below stay at
  // the foot, so a long list of requests gets the whole height and Flows and Environments are still one click away.
  // Before: the tree had no sections; Environments sat among the collections and Flows were inside each one.
  import { tick, type Snippet } from 'svelte'
  import { rowsInView, scrollByToRows } from '$lib/tree/sectionscroll'
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import { readFold, writeFold, type FoldStorage } from '$lib/ui/foldstate'

  let {
    name,
    title,
    count,
    open = false,
    index = 0,
    total = 1,
    action,
    children,
  }: {
    name: string
    title: string
    count?: number
    open?: boolean
    index?: number
    total?: number
    /** A + at the heading's right that shows while it is pointed at or focused (New collection on Requests). */
    action?: { label: string; run: () => void }
    children: Snippet
  } = $props()

  function store(): FoldStorage | undefined {
    try {
      return localStorage
    } catch {
      return undefined
    }
  }
  // svelte-ignore state_referenced_locally
  let shown = $state(readFold(store(), `sidebar:${name}`, open))
  const body = $derived(`sidebar-${name}`)
  // The offset of each pinned heading is the heading's real height, not a guess from a token: with a large font the
  // heading is taller than the row it was sized from, and the pinned ones would overlap.
  let headH = $state(0)

  const MOST_ROWS = 60
  let headEl = $state<HTMLElement>()
  let bodyEl = $state<HTMLElement>()
  const place = () => {
    const list = headEl?.parentElement?.closest<HTMLElement>('[role="tree"]')
    if (!list || !bodyEl) return null
    return { list, rows: bodyEl.getBoundingClientRect(), pinned: { list: list.getBoundingClientRect(), index, total, head: headH } }
  }
  const seen = () => {
    const at = place()
    return !at || rowsInView(at.rows, at.pinned)
  }
  const reveal = () => {
    const at = place()
    at?.list.scrollBy({ top: scrollByToRows(at.rows, at.pinned), behavior: document.documentElement.dataset.animations === 'off' ? 'auto' : 'smooth' })
  }
  // A click on a heading whose rows are out of sight goes to them; it folds only what can be seen.
  // Before: Flows under a long Requests list opened or folded far below the view, so the click showed nothing.
  let wanted = false
  let opening = $state(false)
  function unfolded() {
    opening = false
    if (wanted && !seen()) reveal()
    wanted = false
  }
  // A long section is not laid out again on every frame: it simply opens and shuts.
  const quiet = $derived((count ?? 0) > MOST_ROWS)
  async function toggle() {
    if (shown && !seen()) return reveal()
    shown = !shown
    writeFold(store(), `sidebar:${name}`, shown)
    if (!shown) return
    await tick()
    // Rows still unfolding have no height to be measured yet: look once they are there (introend below).
    if (tokenMs('--t-base')) wanted = true
    else if (!seen()) reveal()
  }
</script>

<section class="section" class:open={shown}>
  <div class="head" bind:this={headEl} bind:offsetHeight={headH} style:--i={index} style:--after={total - 1 - index} style:--hh={headH ? `${headH}px` : undefined}>
    <Button variant="ghost" small aria-expanded={shown} aria-controls={body} data-tree-stop tabindex={-1} onclick={toggle}>
      <span class="title">{title}</span>
      {#if count !== undefined}<span class="n num" aria-label="{count} rows">{count}</span>{/if}
    </Button>
    {#if action}<span class="add"><IconButton icon="plus" size="sm" label={action.label} hint={action.label} onclick={action.run} /></span>{/if}
  </div>
  {#if shown}<div class="body" class:opening bind:this={bodyEl} id={body} role="group" aria-label={title} in:row={{ quiet }} out:row={{ quiet }} onintrostart={() => (opening = true)} onintroend={unfolded}>{@render children()}</div>{/if}
</section>

<style>
  /* Rows still unfolding are drawn in full: WebKit skips for good what content-visibility hid while the box grew (TreeItem). */
  .body.opening :global(.leaf) { content-visibility: visible; }
  /* The section has no box: its heading and rows are children of the scrolling list, so the heading can stay pinned to
     its edges for the whole list (a sticky element cannot leave its parent). */
  .section { display: contents; }
  .head { --h: var(--hh, calc(var(--row-h-lg) + 1px)); position: sticky; top: calc(var(--i) * var(--h)); bottom: calc(var(--after) * var(--h)); z-index: var(--z-handle); background: color-mix(in srgb, var(--panel) 80%, var(--chrome)); /* the card's own, so the pinned heading hides the rows under it without a band */ }
  .head :global(.ghost) { display: flex; align-items: center; width: 100%; justify-content: flex-start; gap: var(--sp-1-5); min-height: var(--row-h-lg); padding: 0 var(--sp-4) 0 var(--sp-2); border-radius: 0; font-size: var(--fs-xs); font-weight: var(--fw-strong); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); }
  /* A plain label, as the mockup's: no band behind it, no fold arrow; it still folds on a click, and the count tells a folded one from an empty one. */
  .head :global(.ghost:hover) { background: none; color: var(--text); }
  /* The + sits before the count and shows while the heading is pointed at or holds the focus. */
  .add { position: absolute; right: calc(var(--sp-4) + 28px); top: 50%; transform: translateY(-50%); opacity: 0; }
  .head:hover .add, .head:focus-within .add { opacity: 1; }
  .n { margin-left: auto; font-weight: var(--fw-normal); letter-spacing: 0; }
  .body { padding: 0 var(--sp-2) var(--sp-1-5); }
</style>
