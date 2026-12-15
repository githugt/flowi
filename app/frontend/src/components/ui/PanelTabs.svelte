<script lang="ts">
  // The tabs of the footer panel, for the room they have: those that fit are tabs, and the rest go into a "More" menu at their end
  // (lib/footer/footertabs.fitTabs). The tab in front and the ones in `keep` are always tabs, so what is open is never in the menu. The
  // tabs are the shared Tabs, so they keep the tablist roles and the arrow keys; the menu is the shared Menu.
  // Before: the tabs scrolled sideways, out of sight, when the window was too narrow for them.
  import type { Snippet } from 'svelte'
  import Button from './Button.svelte'
  import Icon from '../display/Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'
  import Tabs, { type TabItem } from './Tabs.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { fitTabs, tabWidth } from '$lib/footer/footertabs'

  let {
    items,
    active,
    onpick,
    room,
    keep = [],
    label,
    after,
  }: {
    items: TabItem[]
    active: string | null
    onpick: (id: string) => void
    /** Px the tabs and the menu button may take. */
    room: number
    /** Tabs that stay tabs however narrow it gets, besides the one in front. */
    keep?: string[]
    label: string
    /** A mark after a tab's label (a dot, a count of results). */
    after?: Snippet<[TabItem]>
  } = $props()

  const marked = (t: TabItem) => t.count !== undefined || t.mark === true
  const fit = $derived(
    fitTabs(
      items.map((t) => t.id),
      Object.fromEntries(items.map((t) => [t.id, tabWidth(t.label, marked(t), !!t.icon)])),
      room,
      active ? [...keep, active] : keep,
    ),
  )
  const shown = $derived(items.filter((t) => fit.shown.includes(t.id)))
  const hidden = $derived(items.filter((t) => fit.hidden.includes(t.id)))

  let at = $state<MenuAt | null>(null)
  const menu = $derived<MenuItem[]>(hidden.map((t) => ({ label: t.label, title: t.title, count: t.count, onselect: () => onpick(t.id) })))
</script>

<Tabs {label} size="sm" bare items={shown} {active} {onpick} {after} />
{#if hidden.length}
  <Button small variant="ghost" aria-haspopup="menu" aria-expanded={!!at} aria-label="More panels: {hidden.map((t) => t.label).join(', ')}" title="More panels: {hidden.map((t) => t.label).join(', ')}" onclick={(e) => (at = at ? null : anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { above: true }))}>More <Icon name="chevu" size="xs" /></Button>
  {#if at}<Menu {at} minWidth={170} label="More panels" items={menu} onclose={() => (at = null)} />{/if}
{/if}
