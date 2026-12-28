<script lang="ts">
  import type { Snippet } from 'svelte'
  import Icon from './Icon.svelte'

  // How something is going, as a dot and words: a response's code, a server's state, a secret's. The dot is the shape
  // that goes with the colour, so a status never rests on hue alone. A pill (the default) has a tinted background;
  // plain is the dot and the words in the surrounding text.
  // Before: the response pane and the traffic log used a global pill class, and three screens drew their own dot and
  // coloured word. Each tone has its own mark (a tick for ok, a triangle for warn, a cross for bad, a dot for info and neutral; drawn as Icons, since a font's ✓ ▲ ✕ differ by typeface), so the chips of a column differ
  // by shape and not only by hue.
  let {
    tone = '',
    plain = false,
    block = false,
    large = false,
    mark = true,
    children,
  }: {
    tone?: string
    plain?: boolean
    /** Fills the width it is given and centres the words, for a column of codes. */
    block?: boolean
    /** The size of a headline (a response's code): the words at --fs-lg, the mark one step up. */
    large?: boolean
    /** The tick, triangle or cross before the words. Off where the words are a code that already says it (200, 404). */
    mark?: boolean
    children: Snippet
  } = $props()
</script>

<span class="status {tone}" class:plain class:block class:large>{#if !mark}{:else if tone === 'ok'}<Icon name="check" size={large ? 'sm' : 'xs'} />{:else if tone === 'warn'}<Icon name="alert" size={large ? 'sm' : 'xs'} />{:else if tone === 'bad'}<Icon name="close" size={large ? 'sm' : 'xs'} />{/if}{@render children()}</span>

<style>
  .status { display: inline-flex; align-items: center; gap: var(--sp-1-5); padding: 0 var(--sp-2) 0 var(--sp-2); border-radius: var(--r-pill); font: var(--fw-strong) var(--fs-xs)/20px var(--font, system-ui); background: color-mix(in srgb, var(--muted) 20%, transparent); color: var(--text); transition: background-color var(--t-base) var(--ease-out), color var(--t-base) var(--ease-out); }
  /* A tone with no shape of its own (info, and none) keeps a dot. */
  .status:not(.ok, .warn, .bad)::before { content: ''; flex: none; width: 6px; height: 6px; border-radius: 50%; background: var(--muted); }
  .ok { background: var(--ok-t); color: var(--ok-text); }
  .warn { background: var(--warn-t); color: var(--warn-text); }
  .bad { background: var(--fail-t); color: var(--fail-text); }
  .info { background: var(--info-t); color: var(--info-text); }
  .info::before { background: currentColor; }
  .large { font-size: var(--fs-lg); line-height: 28px; padding: 0 var(--sp-3); }
  .plain { padding: 0; background: none; font-weight: inherit; font-size: inherit; line-height: inherit; color: inherit; }
  .plain:not(.ok, .warn, .bad)::before { width: 8px; height: 8px; }
  .block { display: flex; width: 100%; box-sizing: border-box; justify-content: center; }
</style>
