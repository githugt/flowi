<script lang="ts">
  import { claimedOtherHost, linkHost, openExternal } from '$lib/app/openurl'
  import { ui } from '$lib/app/ui.svelte'
  import { renderMarkdown } from '$lib/format/markdown'

  let { text }: { text: string } = $props()

  // Links open in the system browser, never inside the window.
  function onclick(e: MouseEvent) {
    const a = (e.target as HTMLElement).closest('a[data-href]')
    if (a) {
      e.preventDefault()
      // The attribute holds the address as escaped HTML; the DOM has already decoded it.
      const url = a.getAttribute('data-href')!
      const claimed = claimedOtherHost(a.textContent ?? '', url)
      if (!claimed) return void openExternal(url)
      ui.confirm('Open this link?', `The link says ${claimed}, but it goes to ${linkHost(url)}.`, () => void openExternal(url), 'Open')
    }
  }
</script>

<!-- renderMarkdown escapes the source; see lib/format/markdown.ts -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="md" {onclick}>{@html renderMarkdown(text)}</div>

<style>
  .md { line-height: 1.5; -webkit-user-select: text; user-select: text; }
  .md :global(h2), .md :global(h3), .md :global(h4), .md :global(h5) { margin: calc(var(--sp-3) + var(--sp-0-5)) 0 var(--sp-1); font-size: var(--fs-md); }
  .md :global(p) { margin: var(--sp-1) 0; }
  .md :global(ul), .md :global(ol) { margin: var(--sp-1) 0; padding-left: var(--sp-5); }
  .md :global(blockquote) { margin: var(--sp-1) 0; padding: 0 var(--sp-2-5); border-left: 3px solid var(--line); color: var(--muted); }
  .md :global(code) { font: var(--fs-sm) var(--mono); background: var(--bg); padding: 0 var(--sp-1); border-radius: var(--r-sm); }
  .md :global(pre) { background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-2); overflow: auto; font: var(--fs-sm) var(--mono); }
  .md :global(a) { color: var(--accent); }
</style>
