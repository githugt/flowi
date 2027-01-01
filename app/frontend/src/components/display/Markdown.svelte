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
  .md { line-height: 1.55; -webkit-user-select: text; user-select: text; overflow-wrap: break-word; }
  .md :global(h2), .md :global(h3), .md :global(h4), .md :global(h5), .md :global(h6) { margin: calc(var(--sp-3) + var(--sp-0-5)) 0 var(--sp-1); line-height: 1.3; }
  /* The tag is one level under what was written (the page has its own h1): h2 is a "#" heading. */
  .md :global(h2) { font-size: var(--fs-xl); color: var(--md-h1); padding-bottom: var(--sp-0-5); border-bottom: 1px solid var(--line); }
  .md :global(h3) { font-size: var(--fs-lg); color: var(--md-h2); }
  .md :global(h4) { font-size: var(--fs-md); color: var(--md-h3); }
  .md :global(h5) { font-size: var(--fs-md); color: var(--md-h4); }
  .md :global(h6) { font-size: var(--fs-md); color: var(--md-h5); }
  .md :global(h6.h6) { font-size: var(--fs-sm); color: var(--md-h6); }
  .md :global(strong) { color: var(--md-bold); font-weight: var(--fw-bold); }
  .md :global(em) { color: var(--md-italic); }
  .md :global(strong em), .md :global(em strong) { color: var(--md-bold); }
  .md :global(del) { color: var(--muted); text-decoration: line-through; }
  .md :global(del *) { color: inherit; }
  .md :global(mark) { background: var(--md-mark); color: var(--text); padding: 0 var(--sp-0-5); border-radius: var(--r-sm); }
  .md :global(p) { margin: var(--sp-1) 0; }
  .md :global(ul), .md :global(ol) { margin: var(--sp-1) 0; padding-left: var(--sp-5); }
  .md :global(li > ul), .md :global(li > ol) { margin: 0; }
  .md :global(li::marker) { color: var(--muted); }
  .md :global(li.task) { list-style: none; margin-left: calc(-1 * var(--sp-4)); }
  .md :global(li.task input) { margin: 0 var(--sp-0-5) 0 0; vertical-align: -2px; }
  .md :global(li.done) { color: var(--muted); }
  .md :global(hr) { border: 0; border-top: 1px solid var(--line); margin: var(--sp-3) 0; }
  .md :global(table) { display: block; max-width: 100%; overflow-x: auto; border-collapse: collapse; margin: var(--sp-2) 0; }
  .md :global(th), .md :global(td) { border: 1px solid var(--line); padding: var(--sp-1) var(--sp-2); text-align: left; vertical-align: top; }
  .md :global(th) { background: var(--panel); }
  .md :global(.mid) { text-align: center; }
  .md :global(.end) { text-align: right; }
  .md :global(blockquote) { margin: var(--sp-1) 0; padding: 0 var(--sp-2-5); border-left: 3px solid var(--line); color: var(--muted); }
  /* A callout: its tone is a bar, a tint and the colour of its title, which also has a mark. */
  .md :global(.callout) { --tone: var(--info); --tone-text: var(--info-text); margin: var(--sp-2) 0; padding: var(--sp-1) var(--sp-2-5); border-left: 3px solid var(--tone); border-radius: var(--r-md); background: color-mix(in srgb, var(--tone) 9%, transparent); }
  .md :global(.c-tip), .md :global(.c-example) { --tone: var(--data); --tone-text: var(--data-text); }
  .md :global(.c-ok) { --tone: var(--ok); --tone-text: var(--ok-text); }
  .md :global(.c-warn) { --tone: var(--warn); --tone-text: var(--warn-text); }
  .md :global(.c-bad) { --tone: var(--fail); --tone-text: var(--fail-text); }
  .md :global(.c-quote) { --tone: var(--muted); --tone-text: var(--text); }
  .md :global(.c-idea) { --tone: var(--c-amber); --tone-text: color-mix(in srgb, var(--c-amber) 60%, var(--text)); }
  .md :global(.callout-bulb) { width: 1.2em; height: 1.2em; vertical-align: -0.22em; color: var(--c-amber); }
  .md :global(.callout-title) { margin: 0; color: var(--tone-text); font-weight: var(--fw-bold); }
  /* A folding one reads mark, title, chevron: the browser's own marker, in front, is put away. */
  .md :global(summary.callout-title) { cursor: pointer; display: block; list-style: none; }
  .md :global(summary.callout-title::-webkit-details-marker) { display: none; }
  .md :global(summary.callout-title::after) { content: ''; display: inline-block; width: 0.4em; height: 0.4em; margin-left: 0.6em; border-right: 2px solid currentColor; border-bottom: 2px solid currentColor; transform: translateY(-0.15em) rotate(-45deg); }
  .md :global(details[open] > summary.callout-title::after) { transform: translateY(-0.2em) rotate(45deg); }
  .md :global(.callout-title strong), .md :global(.callout-title em) { color: inherit; }
  .md :global(code) { font: var(--fs-sm) var(--mono); color: var(--md-code); background: var(--bg); border: 1px solid var(--line); padding: 0 var(--sp-1); border-radius: var(--r-sm); }
  .md :global(pre) { background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-2); overflow: auto; font: var(--fs-sm) var(--mono); }
  .md :global(pre code) { color: var(--text); background: none; border: 0; padding: 0; }
  .md :global(a) { color: var(--accent); }
</style>
