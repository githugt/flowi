<script lang="ts">
  import type { Snippet } from 'svelte'
  import Icon from './Icon.svelte'
  import { readFold, writeFold, type FoldStorage } from '$lib/ui/foldstate'

  // The tiles at the head of a tool page, under a line that folds them away: open while the page has nothing on it,
  // folded once it has, and as the person last left it after that.
  // Before: they stood open on every visit and pushed what the page is for down the screen.
  let {
    name,
    title,
    summary = '',
    empty = false,
    children,
  }: {
    /** What the choice is remembered under. */
    name: string
    title: string
    /** What the folded line still says: the numbers that matter. */
    summary?: string
    empty?: boolean
    children: Snippet
  } = $props()

  function store(): FoldStorage | undefined {
    try {
      return localStorage
    } catch {
      return undefined
    }
  }
  // The person's choice, or null while they have made none: readFold gives back the fallback then.
  function stored(): boolean | null {
    const a = readFold(store(), name, false)
    return a === readFold(store(), name, true) ? a : null
  }
  // svelte-ignore state_referenced_locally
  let choice = $state(stored())
  const open = $derived(choice ?? empty)

  // The line is folded from here, not by the browser, so what is on screen and what is kept cannot differ.
  function clicked(e: MouseEvent) {
    e.preventDefault()
    choice = !open
    writeFold(store(), name, choice)
  }
</script>

<details {open}>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <summary onclick={clicked}><Icon name={open ? 'chevd' : 'chevr'} size="xs" /><span class="title">{title}</span>{#if summary}<span class="sum">{summary}</span>{/if}</summary>
  <div class="body">{@render children()}</div>
</details>

<style>
  summary { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-3); list-style: none; cursor: pointer; color: var(--muted); font-size: var(--fs-sm); }
  summary::-webkit-details-marker { display: none; }
  summary:hover { color: var(--text); }
  .title { font-weight: var(--fw-strong); }
  .body { margin-top: var(--sp-2); }
</style>
