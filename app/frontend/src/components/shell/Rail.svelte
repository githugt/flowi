<script lang="ts">
  // The sidebar folded to a narrow rail: icons for the tree's three groups and the tools that stay (Secrets, Import,
  // Settings). Pointing at a group opens the whole tree as a floating panel over the canvas (nothing moves); it
  // closes when the pointer leaves, unless pinned open, and stays while a button is held (a request being dragged out
  // of it). "Pin open" puts the sidebar back for this kind of tab.
  import { onMount, tick } from 'svelte'
  import { on } from '$lib/app/bus'
  import { app } from '$lib/app/app.svelte'
  import { isMac } from '$lib/menu/commands'
  import { areaHeading, areaTitle, HOVER_OPEN_MS, railTools } from '$lib/tree/railtools'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import Icon from '../display/Icon.svelte'
  import Logo from '../display/Logo.svelte'
  import MainMenuButton from './MainMenuButton.svelte'
  import Sidebar from './Sidebar.svelte'
  import type { RailGroup } from '$lib/tree/railgroups'
  import type { Screen } from '$lib/app/screens'
  import { ui } from '$lib/app/ui.svelte'
  import IconButton from '../ui/IconButton.svelte'

  let { width, onexpand, onpin }: { width: number; onexpand: () => void; onpin: () => void } = $props()

  let peek = $state(false)
  let shown = $state<RailGroup | ''>('')
  let closing: ReturnType<typeof setTimeout> | undefined
  const { pinned: tools, more, settings } = railTools()
  let moreOpen = $state(false)
  let moreAt = $state<MenuAt>({ x: 0, y: 0 })
  const moreItems = $derived<MenuItem[]>(more.map((t, i) => ({ label: t.title, heading: areaHeading(more, i), icon: t.icon, active: app.active === t.id, onselect: () => app.openScreen(t.id, t.title) })))
  // The pinned tools, then ⋯ for the rest, then Settings: one list, so each is drawn the same way.
  // Simple keeps five: Requests, Search, Environments, Secrets and Settings; Advanced has every group and tool.
  const railButtons = $derived(
    app.advanced
      ? [...tools, { id: 'more', title: 'More tools', icon: 'more', rail: true, menu: '' }, ...(settings ? [settings] : [])]
      : [...tools.filter((t) => t.id === 'screen:secrets'), ...(settings ? [settings] : [])],
  )
  function toggleMore(button: HTMLElement) {
    moreAt = anchorAt(button.getBoundingClientRect(), { above: true, gap: -2 })
    moreOpen = !moreOpen
  }
  const moreActive = $derived(more.some((s) => s.id === app.active))
  const everyGroup = [
    { icon: 'tree', title: 'Collections', id: 'collections' as RailGroup },
    { icon: 'variables', title: 'Environments', id: 'environments' as RailGroup },
    { icon: 'flow', title: 'Flows', id: 'flows' as RailGroup },
  ]
  const groups = everyGroup

  // Resting the pointer on the rail opens the tree after a moment, so crossing it on the way elsewhere does not; a click
  // (or the keyboard) opens it at once. Before: the tree opened the instant the pointer touched the rail.
  let opening: ReturnType<typeof setTimeout> | undefined
  function enter(group: RailGroup | '' = '') {
    clearTimeout(closing)
    peek = true
    if (group) shown = group
  }
  function hover(group: RailGroup | '' = '') {
    clearTimeout(closing)
    if (peek) return void (group && (shown = group))
    clearTimeout(opening)
    opening = setTimeout(() => enter(group), HOVER_OPEN_MS)
  }
  // The Jump to field has the focus: the panel stays when the pointer leaves, and goes with a click elsewhere or Escape.
  const typing = () => !!wrap?.contains(document.activeElement) && document.activeElement instanceof HTMLInputElement
  function leave(e: PointerEvent) {
    clearTimeout(opening)
    // A held button means a drag from the tree is under way: the tree stays until it is dropped.
    if (e.buttons || typing() || ui.menu) return
    clearTimeout(closing)
    closing = setTimeout(() => (peek = false), 250)
  }
  // After a drag out of the tree the pointer is wherever it was dropped; if that is still over the panel, leaving it
  // closes it as usual (a release over the workspace menu must not).
  let wrap: HTMLElement | undefined
  function dropped(e: PointerEvent) {
    if (!peek || wrap?.contains(e.target as Node)) return
    closing = setTimeout(() => (peek = false), 600)
  }
  // A click on a row opens it and puts the panel away; the workspace button and its menu in the head, and the Jump to
  // field, are not rows.
  function opened(e: MouseEvent) {
    if ((e.target as HTMLElement).closest('.head, .wsrow, .shead, .jump')) return
    peek = false
  }
  function pressedOutside(e: PointerEvent) {
    // A row's context menu is drawn by the window, outside this panel: pressing in it is not pressing outside.
    if (peek && !ui.menu && !wrap?.contains(e.target as Node)) peek = false
  }
  // The panel stays under a context menu opened from one of its rows (the pointer is over the menu, not the panel, so
  // it would have closed). When the menu is gone the panel goes too, unless the pointer is back over it.
  // Before: right-clicking a row of the floating panel opened the menu and closed the panel under it.
  let menuWas = false
  $effect(() => {
    const open = !!ui.menu
    if (menuWas && !open && peek && !wrap?.matches(':hover')) {
      clearTimeout(closing)
      closing = setTimeout(() => (peek = false), 600)
    }
    menuWas = open
  })
  function escaped(e: KeyboardEvent) {
    // The Jump to field takes the first Escape to clear itself (and says so by cancelling the event).
    if (peek && e.key === 'Escape' && !e.defaultPrevented) {
      peek = false
      // The focus goes back to the icon that opened the panel, not to the page.
      if (wrap?.contains(document.activeElement)) opener?.focus()
    }
  }

  // A click (Enter or Space on the icon too) opens the panel and moves the focus into its tree, which comes after every
  // tool button in the tab order. Focusing an icon no longer opens it: tabbing past the rail must not open the tree.
  // Before: focus opened the panel, aria-expanded was the same on all three icons, and Tab went through the tools first.
  let opener: HTMLElement | undefined
  async function openGroup(g: RailGroup, button: HTMLElement) {
    opener = button
    enter(g)
    await tick()
    wrap?.querySelector<HTMLElement>('.peek [data-tree-stop][tabindex="0"]')?.focus()
  }

  // Cmd/Ctrl+K while the sidebar is folded shows the panel with its Jump to field focused, without pinning it.
  onMount(() =>
    on('jump', async () => {
      enter(shown || 'collections')
      await tick()
      // The panel's field is behind its search button: open it first.
      if (!wrap?.querySelector('.jump input')) {
        wrap?.querySelector<HTMLButtonElement>('button[aria-label="Search the list"]')?.click()
        await tick()
      }
      const field = wrap?.querySelector<HTMLInputElement>('.jump input')
      field?.focus()
      field?.select()
    }),
  )
  // Whatever opened a tab (Enter in the field, a row) puts the panel away.
  let lastActive = app.active
  $effect(() => {
    if (app.active === lastActive) return
    lastActive = app.active
    peek = false
  })
</script>

<svelte:window onpointerup={dropped} onpointerdown={pressedOutside} onkeydown={escaped} />

<div class="wrap" bind:this={wrap} onpointerenter={() => hover()} onpointerleave={leave} role="presentation">
  <!-- The main menu button is on the window's frame, level with the tab bar, and the rail's card starts under it, level with the work card. -->
  <div class="spacer"><MainMenuButton /></div>
  <nav class="rail" aria-label="Sidebar">
    <button class="homebtn" class:on={app.active === 'screen:home'} title="Home" aria-label="Home" aria-current={app.active === 'screen:home' ? 'page' : undefined} onclick={() => app.openScreen('screen:home', 'Home')}><Logo size={22} /></button>
    <button class="expand" title="Show the sidebar" aria-label="Show the sidebar" onclick={onexpand}><Icon name="list" /></button>
    <IconButton icon="search" size="md" label="Search" hint={`Search · ${isMac() ? '⌘K' : 'Ctrl+K'}`} onclick={() => app.onMenu('jump')} />
    {#each groups as g}
      <button title={`${g.title}: show the tree`} aria-label={g.title} aria-haspopup="tree" aria-expanded={peek && shown === g.id} aria-controls="rail-panel" onpointerenter={() => hover(g.id)} onclick={(e) => void openGroup(g.id, e.currentTarget)}><Icon name={g.icon} /></button>
      {#if g.id === 'collections'}
        <IconButton icon="plus" size="sm" label="New collection" hint="New collection" onclick={() => (ui.newCollection = true)} />
      {/if}
    {/each}
    <span class="grow"></span>
    {#each railButtons as t, i (t.id)}
      {@const isMore = t.id === 'more'}
      {@const area = (t as Screen).area}
      <!-- A rule where one area (Runner, Build, Environments, Quality) gives way to the next; each tool's tooltip names its area. -->
      {#if area && i > 0 && area !== (railButtons[i - 1] as Screen).area}<span class="areasep" role="separator" aria-hidden="true"></span>{/if}
      <button title={isMore ? 'More tools' : areaTitle(t as Screen)} aria-label={t.title} aria-haspopup={isMore ? 'menu' : undefined} aria-expanded={isMore ? moreOpen : undefined} class:on={isMore ? moreActive || moreOpen : app.active === t.id} onclick={(e) => (isMore ? toggleMore(e.currentTarget) : app.openScreen(t.id, t.title))}>{#if isMore}⋯{:else}<Icon name={t.icon} />{/if}</button>
    {/each}
    {#if moreOpen}<Menu at={moreAt} label="More tools" items={moreItems} onclose={() => (moreOpen = false)} />{/if}
  </nav>
  {#if peek}
    <div class="peek" id="rail-panel" role="presentation" onclick={opened}>
      <Sidebar {width} peek group={shown} onpin={onpin} />
    </div>
  {/if}
</div>

<style>
  .wrap { position: relative; flex: none; display: flex; flex-direction: column; }
  .rail { width: 40px; box-sizing: border-box; display: flex; flex-direction: column; align-items: center; gap: var(--sp-0-5); padding: var(--sp-1-5) var(--sp-1) var(--sp-2); background: color-mix(in srgb, var(--panel) 80%, var(--chrome)); border: 1px solid var(--line); border-radius: var(--r-xl); box-shadow: var(--card-shadow); margin: 0 0 var(--sp-2) var(--sp-2); flex: 1; min-height: 0; overflow-y: auto; scrollbar-width: none; }
  /* Before: with the bottom panel open in a 900 px window the rail was taller than its room and Settings ran over the panel's tabs; now it scrolls. */
  .spacer { height: 44px; flex: none; --wails-draggable: drag; width: calc(40px + var(--sp-2)); padding-left: var(--sp-2); box-sizing: border-box; display: flex; align-items: center; justify-content: center; }
  .grow { flex: 1; }
  .areasep { width: 16px; height: 1px; background: var(--line); margin: var(--sp-1) 0; flex: none; }
  .rail button { background: none; border: 0; border-radius: var(--r-md); color: var(--muted); padding: var(--sp-1-5); display: grid; place-items: center; }
  .rail button:hover { color: var(--text); background: var(--tint-hover); }
  .rail button.on { color: var(--accent); background: var(--tint-sel); }
  .expand { margin-bottom: var(--sp-1-5); }
  .rail .homebtn { margin-bottom: var(--sp-2); padding: var(--sp-1-5); }
  .rail .homebtn.on { background: var(--tint-sel); }
  /* Floating, over the canvas: the layout does not move. */
  /* Starts level with the work card, under the tab bar: nothing of the tab bar shows through, and the card casts its own shadow (Sidebar). */
  .peek { position: absolute; z-index: var(--z-menu); top: 44px; bottom: 0; left: 40px; display: flex; }
</style>
