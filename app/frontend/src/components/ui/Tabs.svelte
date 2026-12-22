<script lang="ts">
  import { underline } from '$lib/ui/motion'
  // One tab bar for the window: tablist roles, one tab stop with the arrow keys, Home and End moving inside it, and a
  // count badge. The tab in front has the accent line under it.
  // Before: seven hand-made bars with their own padding and badges, most without arrow keys, some without a tab role.
  import type { Snippet } from 'svelte'
  import { tabKeyTarget } from '$lib/keys/tabkeys'
  import Icon from '../display/Icon.svelte'

  export interface TabItem {
    id: string
    label: string
    /** A number shown after the label (matches, rows, messages). */
    count?: number
    /** 'fail' paints the count as a failure (problems that are errors). */
    tone?: 'fail'
    title?: string
    disabled?: boolean
    /** Something follows the label through `after` (a dot, a pill), so the tab is wider than its words. */
    mark?: boolean
    /** An icon in place of the words (the label is still what a screen reader and the tooltip say). The tab in front is a tinted pill, not a line. */
    icon?: string
    /** The tab is a small pill of its own, with the words (a status in a bar, such as Problems). */
    chip?: boolean
    /** A colour (`var(--ic-teal)`) for the line under the tab while it is in front, as the request's sections do. A tab behind has no line, so the strip stays quiet and only the open tab shows its colour. None keeps the accent line. */
    color?: string
  }

  let {
    items,
    active,
    onpick,
    label,
    fill = false,
    wrap = false,
    bare = false,
    vertical = false,
    size = 'md',
    after,
    children,
  }: {
    items: TabItem[]
    /** The tab in front; null when none is (a search is showing every section, a panel is shut). */
    active: string | null
    onpick: (id: string) => void
    label?: string
    /** Tabs share the width equally. */
    fill?: boolean
    /** Tabs go on a second line instead of overflowing. */
    wrap?: boolean
    /** For a bar that sits in a row of its own: no rule under it, the tabs as tall as the row, and it scrolls sideways
     *  when the tabs do not fit. The row sets the height. */
    bare?: boolean
    /** A list down the side of a screen: the tabs are rows, and Up and Down move between them. */
    vertical?: boolean
    size?: 'sm' | 'md'
    /** Something after one tab's label that a number cannot say: a status pill, a dot. */
    after?: Snippet<[TabItem]>
    /** What follows the tabs at the far end, such as a pin. */
    children?: Snippet
  } = $props()

  let list = $state<HTMLDivElement>()
  const enabled = $derived(items.filter((i) => !i.disabled))
  // The tab stop is the one in front, else the first that can be chosen.
  const stop = $derived(enabled.find((i) => i.id === active)?.id ?? enabled[0]?.id)

  function keys(e: KeyboardEvent) {
    const at = enabled.findIndex((i) => i.id === (e.target as HTMLElement).dataset.tab)
    const to = tabKeyTarget(e.key, at, enabled.length, vertical)
    if (to === null) return
    e.preventDefault()
    const id = enabled[to].id
    onpick(id)
    list?.querySelector<HTMLElement>(`[data-tab="${CSS.escape(id)}"]`)?.focus()
  }
</script>

<div class="tabs {size}" class:fill class:wrap class:bare class:wide={!!children} class:vertical role="tablist" tabindex="-1" aria-label={label} aria-orientation={vertical ? 'vertical' : undefined} bind:this={list} onkeydown={keys} use:underline={active}>
  {#each items as t (t.id)}
    <button
      type="button"
      role="tab"
      data-tab={t.id}
      aria-selected={active === t.id}
      tabindex={t.id === stop ? 0 : -1}
      class:on={active === t.id}
      class:icon={!!t.icon}
      class:chip={t.chip}
      class:toned={!!t.color}
      style:--tone={t.color}
      disabled={t.disabled}
      title={t.title}
      aria-label={t.icon ? t.label : undefined}
      onclick={() => onpick(t.id)}>{#if t.icon}<Icon name={t.icon} size="md" />{:else}{t.label}{/if}{#if t.count !== undefined}<span class="count" class:fail={t.tone === 'fail'}>{t.count}</span>{/if}{#if after}{@render after(t)}{/if}</button>
  {/each}
  {#if children}<span class="grow"></span>{@render children()}{/if}
</div>

<style>
  .tabs { position: relative; display: flex; align-items: center; gap: var(--sp-0-5); border-bottom: 1px solid var(--line); flex: none; }
  .tabs.wrap { flex-wrap: wrap; }
  .tabs.bare { flex: 0 1 auto; min-width: 0; align-self: stretch; border-bottom: 0; overflow-x: auto; scrollbar-width: none; gap: 0; }
  .tabs.bare.wide { flex: 1; }
  button { display: flex; gap: var(--sp-1-5); align-items: baseline; background: none; border: 0; border-bottom: 2px solid transparent; margin-bottom: -1px; color: var(--muted); font: inherit; white-space: nowrap; cursor: pointer; }
  .bare button { align-self: stretch; align-items: center; margin-bottom: 0; }
  .md button { padding: var(--sp-1-5) var(--sp-3); }
  .sm button { padding: var(--sp-1) var(--sp-2); font-size: var(--fs-sm); }
  /* The strip over a pane has the room of a pane: the narrower padding is what let four tabs fit before. */
  .md.bare button { padding: 0 var(--sp-2-5); }
  .fill button { flex: 1; justify-content: center; align-items: center; height: var(--tabbar-h); padding-block: 0; }
  button:hover:not(:disabled) { color: var(--text); }
  button.on { color: var(--text); border-bottom-color: var(--accent); }
  /* A coloured tab takes its colour for the line only while it is in front; behind, it is as quiet as any other. */
  button.toned.on { border-bottom-color: var(--tone); }
  button:disabled { opacity: var(--op-disabled); cursor: default; }
  .count { color: var(--text); font-size: var(--fs-sm); padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 22%, transparent); }
  .count.fail { background: var(--fail-t); color: var(--fail-text); font-weight: var(--fw-bold); }
  /* An icon tab: the tab in front is a tinted pill, and a count sits on it as a small badge. */
  .tabs button.icon { align-items: center; gap: var(--sp-1); margin: 0; border-bottom: 0; border-radius: var(--r-md); padding: var(--sp-1) var(--sp-1-5); }
  .tabs.bare button.icon { align-self: center; }
  .tabs button.icon.on { background: var(--tint-sel); }
  /* A chip tab: a pill with its words, and the count inside it. */
  .tabs button.chip { align-self: center; border-bottom: 0; border-radius: var(--r-pill); background: var(--tint-hover); padding: var(--sp-0-5) var(--sp-2-5); }
  .tabs button.chip.on { background: var(--tint-sel); }
  .grow { flex: 1; }
  .tabs.vertical { flex-direction: column; align-items: stretch; border-bottom: 0; }
  .vertical button { align-items: center; justify-content: space-between; padding: var(--sp-1-5) var(--sp-2); margin-bottom: 0; border-bottom: 0; border-radius: var(--r-md); text-align: left; }
  .vertical .on { background: var(--tint-sel); font-weight: var(--fw-strong); }
</style>
