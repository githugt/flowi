<script lang="ts">
  import { windowPaste } from '$lib/request/paste'
  import { loadActive, rememberable, saveActive } from '$lib/app/activetab'
  import { watermarkHints } from '$lib/home/watermark'
  import { isMac } from '$lib/menu/commands'
  import { createTabSaver } from '$lib/app/tabsave'
  import Button from './components/ui/Button.svelte'
  import { markerAt, slotAmong } from '$lib/ui/reorder'
  import { runnerScreen, tabIconOf } from '$lib/app/screens'
  import { tabToneOf } from '$lib/tree/railtools'
  import { pageCollection } from '$lib/collection/collectionpage'
  import { onMount, tick } from 'svelte'
  import { on } from '$lib/app/bus'
  import { SessionService, WorkspaceService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { closeNotice, closePlan, hasFolder, type CloseMode } from '$lib/menu/tabmenu'
  import { app } from '$lib/app/app.svelte'
  import Sidebar from './components/shell/Sidebar.svelte'
  import WindowControls from './components/shell/WindowControls.svelte'
  import { createActivityHub } from '$lib/run/activityhub.svelte'
  import { activityItems, serviceItems } from '$lib/run/activity'
  import Splitter from './components/ui/Splitter.svelte'
  import Rail from './components/shell/Rail.svelte'
  import EnvPicker from './components/env/EnvPicker.svelte'
  import { BACK_NOTE, FOLD_NOTE, foldOnOpen, loadPins, savePins, shouldExplainFold, type TabKind } from '$lib/tree/sidebar'
  import Verb from './components/display/Verb.svelte'
  import Icon from './components/display/Icon.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { newMenu, promptNewEnvironment, rowDeleter } from '$lib/menu/menus'
  import EnvOffers from './components/env/EnvOffers.svelte'
  import { drawer, room } from '$lib/ui/motion'
  import { reorders, tuck } from '$lib/ui/motion'
  import { tabLive, tabLiveWords } from '$lib/app/tablive'
  import TabGroupChip from './components/shell/TabGroupChip.svelte'
  import { barOf, dropIndex } from '$lib/app/tabgroups'
  import { groupMenuItems, tabGroupItems } from '$lib/app/tabgroupmenu'

  let sidebarWidth = $state(260)

  // What is going on and what just finished, for the Activity card in the sidebar and the Activity panel in the footer: one list, one state.
  const activity = $derived([...activityItems(app.tabs, app.lives, app.flows, app.requests, (t) => app.find(t.node)?.label ?? t.label, (t) => app.find(t.node)?.method), ...serviceItems(app.services)])
  const hub = createActivityHub(() => activity)

  // The sidebar folds to a rail when a flow or Settings opens (the graph, the form, want the room) unless pinned open; a request leaves it
  // as it was. The pin is kept for each kind of tab.
  const store = (() => {
    try {
      return localStorage
    } catch {
      return { getItem: () => null, setItem: () => {} }
    }
  })()
  let pins = $state(loadPins(store))
  let collapsed = $state(false)
  // The window folded it for a flow (not the person): the one fold a request gives back. `told` is the quiet note in the
  // sidebar's foot after it came back, until the person goes on or dismisses it.
  let autoFolded = $state(false)
  let told = $state(false)
  const kindOf = (node: string): TabKind => {
    const k = app.tabs.find((t) => t.node === node)?.kind
    if (node === 'screen:settings') return 'settings'
    return k === 'flow' || k === 'request' ? k : 'other'
  }
  let lastActive = ''
  $effect(() => {
    const active = app.active
    if (active === lastActive) return
    lastActive = active
    const was = collapsed
    const next = foldOnOpen(kindOf(active), { collapsed, auto: autoFolded }, pins, app.sidebarMode)
    collapsed = next.collapsed
    autoFolded = next.auto
    told = next.returned
    if (!was && collapsed && app.restored && app.sidebarMode === 'auto' && shouldExplainFold(store)) ui.toast(FOLD_NOTE)
  })
  // Ctrl+B and the palette fold or unfold it: by hand, so a request does not undo it.
  onMount(() => on('toggle-sidebar', () => ((collapsed = !collapsed), (autoFolded = false), (told = false))))
  // Pinning is for the kind of tab in front (a screen counts as a request tab).
  function pinOpen() {
    const kind = kindOf(app.active) === 'flow' ? 'flow' : 'request'
    pins[kind] = true
    savePins(store, pins)
    collapsed = false
    autoFolded = false
  }
  function fold() {
    const kind = kindOf(app.active) === 'flow' ? 'flow' : 'request'
    pins[kind] = false
    savePins(store, pins)
    collapsed = true
    autoFolded = false
    told = false
  }
  import Overlays from './components/overlays/Overlays.svelte'
  import PasteOffer from './components/request/PasteOffer.svelte'
  import HomeScreen from './components/screens/HomeScreen.svelte'
  import Logo from './components/display/Logo.svelte'
  import WelcomeScreen from './components/screens/WelcomeScreen.svelte'
  import Announcements from './components/shell/Announcements.svelte'
  import Busy from './components/display/Busy.svelte'
  import { crashDetails } from '$lib/app/crashtext'
  import { copy } from '$lib/ui/clip'
  import Footer from './components/shell/Footer.svelte'
  import RecordBar from './components/record/RecordBar.svelte'
  import { runner } from '$lib/run/runnerstate.svelte'
  import { changesCollection } from '$lib/collection/changes'
  import { notebookOf } from '$lib/notebooks/notebooks'
  import IconButton from './components/ui/IconButton.svelte'
  import { bandColour, envSwatch } from '$lib/env/envcolours'
  import { createAltTap, isWindows } from '$lib/menu/altmenu'
  import { actionForKey, pageAnswersShortcuts } from '$lib/menu/mainmenu'
  import { afterClose, stripKey, tabStop } from '$lib/keys/stripkeys'
  import { Events } from '@wailsio/runtime'
  import { loadZoom, saveZoom, zoomForKey } from '$lib/keys/zoom'
  import { windowTitle } from '$lib/app/wintitle'
  import { windowKeyAction } from '$lib/keys/shortcuts'

  onMount(() => app.init())

  // Ctrl or Cmd with + - 0 zooms the whole window; the zoom is kept for the next start.
  onMount(() => {
    let zoom = loadZoom()
    const apply = () => ((document.documentElement.style as CSSStyleDeclaration & { zoom: string }).zoom = String(zoom))
    apply()
    const keys = (e: KeyboardEvent) => {
      const next = zoomForKey(e, zoom)
      if (next === null) return
      e.preventDefault()
      zoom = next
      apply()
      saveZoom(zoom)
    }
    window.addEventListener('keydown', keys)
    return () => window.removeEventListener('keydown', keys)
  })

  // Tab keys that need no menu item, and the "?" sheet. Not while a text field has the keyboard.
  onMount(() => {
    const keys = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null
      const typing = !!t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName) || !!t.closest?.('.cm-editor'))
      const action = windowKeyAction(e, typing)
      if (!action) return
      e.preventDefault()
      app.onMenu(action)
    }
    window.addEventListener('keydown', keys)
    return () => window.removeEventListener('keydown', keys)
  })

  // Linux has no native menu to carry the shortcuts, and on Windows the bar is hidden until Alt: the page answers them
  // (the menu button lists them).
  onMount(() => {
    if (!pageAnswersShortcuts(navigator.userAgent)) return
    const keys = (e: KeyboardEvent) => {
      const action = actionForKey(e)
      if (!action) return
      e.preventDefault()
      app.onMenu(action)
    }
    window.addEventListener('keydown', keys)
    return () => window.removeEventListener('keydown', keys)
  })

  // On Windows the menu bar stays hidden until Alt is tapped (the Go side hides it and answers this event).
  onMount(() => {
    if (!isWindows(navigator.userAgent)) return
    const alt = createAltTap(() => Events.Emit('toggle-menu-bar'))
    const down = (e: KeyboardEvent) => alt.keydown(e)
    const up = (e: KeyboardEvent) => alt.keyup(e)
    const cancel = () => alt.cancel()
    window.addEventListener('keydown', down)
    window.addEventListener('keyup', up)
    window.addEventListener('pointerdown', cancel)
    window.addEventListener('blur', cancel)
    return () => {
      window.removeEventListener('keydown', down)
      window.removeEventListener('keyup', up)
      window.removeEventListener('pointerdown', cancel)
      window.removeEventListener('blur', cancel)
    }
  })

  // The open tabs are kept for the next session, once the last one's are back.
  // A burst of changes (a drag reorder) is one save, and the same ids again (another tab became active) is none.
  const saveTabs = createTabSaver((rows) => SessionService.SaveTabs(rows))
  $effect(() => {
    const rows = app.tabRows
    if (app.restored) saveTabs(rows)
  })
  // The groups are kept with them: as one text, so the same saver waits for the changes to stop and skips what it has saved.
  const saveGroups = createTabSaver((kept) => SessionService.SaveTabGroups(JSON.parse(kept[0])))
  $effect(() => {
    const kept = JSON.stringify(app.groupsToKeep)
    if (app.restored) saveGroups([kept])
  })
  // What the bar draws: tabs, and a chip before the first tab of each group; the tabs of a folded group are left out,
  // except the open one: folding a group never takes the tab you are on off the bar.
  const bar = $derived(barOf(app.tabs, app.groups, app.active))
  const shown = $derived(bar.flatMap((i) => (i.kind === 'tab' ? [i.tab.node] : [])))
  // A curl command, an API description or a request file pasted anywhere that does not take text is offered for
  // import: the offer opens with no request to fill, so it only imports.
  function onWindowPaste(e: ClipboardEvent) {
    const text = e.clipboardData?.getData('text/plain') ?? ''
    const kind = windowPaste(e.target, text, e.defaultPrevented || !!app.pasteOffer)
    if (!kind) return
    e.preventDefault()
    app.pasteOffer = { node: '', kind, text, http: false, field: null }
  }

  // Which of them is in front is kept too (a screen in front leaves the last document as it was).
  $effect(() => {
    if (!app.restored) return
    saveActive(rememberable(app.active, app.tabRows, loadActive()))
  })

  // An error shown over the tabs belongs to what was being done: switching tab leaves it behind.
  let shownOn = app.active
  $effect(() => {
    const now = app.active
    if (now === shownOn) return
    shownOn = now
    app.error = ''
  })

  const tab = $derived(app.tabs.find((t) => t.node === app.active))
  // The window title follows the open tab.
  $effect(() => {
    document.title = windowTitle(tab ? (app.find(tab.node)?.label ?? tab.label) : '', tab ? app.isDirty(tab.node) : false)
  })
  // The picker takes the colour of the environment it shows, so a production one cannot be mistaken for a test one.
  const selectedSwatch = $derived(envSwatch(app.tree?.envColours?.[app.tree?.selected ?? '']))
  const band = $derived(bandColour(app.tree))
  // The environment chip's panel (EnvPicker): where it opens, when it is open.
  let envPicker = $state<{ x: number; y: number } | null>(null)
  const openEnvironment = (name: string) => {
    const n = app.environmentNode(name)
    if (n) void app.open(n)
  }
  // A collection that comes to the front brings up the environment it is pinned to (lib/env/envpin).
  $effect(() => {
    app.active
    app.tree
    if (app.restored) app.followPin()
  })

  // Tabs are reordered by dragging with the pointer (the browser's own drag and drop
  // is not reliable in the window's web view). A press only becomes a drag after a few pixels.
  // The drag listens on the window, not with a pointer capture on the tab: moving the tab
  // in the page drops its capture, and the rest of the drag went astray.
  // While a tab is dragged it stays in place, dimmed; a copy follows the pointer (x, y) and a bar
  // marks where it would drop (markX, between tabs). The tabs move once, on release: moving them
  // under the pointer as it went left nothing to show where the tab would land.
  let tabDrag = $state<{ node: string; group?: string; startX: number; active: boolean; x: number; y: number; slot: number; to: number; into?: string; join?: string; out?: boolean; markX: number } | null>(null)
  let strip = $state<HTMLDivElement>()
  let dragged = false // the click that ends a drag is not a click on the tab

  // Right-click on a tab: close it, the others or those to its right (a tab with unsaved edits stays), show its folder.
  async function tabMenu(e: MouseEvent, node: string) {
    e.preventDefault()
    const { clientX: x, clientY: y } = e
    const deleter = hasFolder(node) ? await rowDeleter(node).catch(() => null) : null
    const nodes = app.tabs.map((t) => t.node)
    const bulk = async (mode: CloseMode) => {
      const plan = closePlan(nodes, node, mode, (id) => app.isDirty(id))
      await app.closeAll(plan.close)
      const note = closeNotice(plan.close.length, plan.keep.length)
      if (note) ui.toast(note)
    }
    ui.openMenu(x, y, [
      { label: 'Close', run: () => app.requestClose(node) },
      { label: 'Close others', disabled: nodes.length < 2, run: () => bulk('others') },
      { label: 'Close to the right', disabled: nodes.indexOf(node) >= nodes.length - 1, run: () => bulk('right') },
      { separator: true, label: '', run: () => {} },
      ...tabGroupItems(node),
      ...(hasFolder(node) ? [{ separator: true, label: '', run: () => {} }, { label: 'Show folder', run: () => void WorkspaceService.RevealLocation(node).catch(ui.fail) }] : []),
      ...(deleter ? [{ separator: true, label: '', run: () => {} }, deleter] : []),
    ])
  }

  function chipMenu(e: MouseEvent, id: string) {
    e.preventDefault()
    ui.openMenu(e.clientX, e.clientY, groupMenuItems(id))
  }

  // A tab or a group's chip is pressed: a few pixels of movement make it a drag. `group` is the chip's group.
  function tabDown(e: PointerEvent, node: string, group?: string) {
    if (e.button !== 0 || (e.target as HTMLElement).closest('.x')) return
    tabDrag = { node, group, startX: e.clientX, active: false, x: e.clientX, y: e.clientY, slot: -1, to: -1, markX: 0 }
    window.addEventListener('pointermove', tabMove)
    window.addEventListener('pointerup', tabUp)
    window.addEventListener('pointercancel', tabUp)
  }

  function tabMove(e: PointerEvent) {
    if (!tabDrag || !strip) return
    if (!(e.buttons & 1)) return tabUp() // released where no pointerup reached us
    if (!tabDrag.active && Math.abs(e.clientX - tabDrag.startX) < 5) return
    const { node, group } = tabDrag
    // The tabs it may land between: the visible ones that are not the tab, or not of the group, being dragged.
    const others = [...strip.querySelectorAll<HTMLElement>('[data-tab]')].filter((t) => (group ? !nodesIn(group).includes(t.dataset.tab ?? '') : t.dataset.tab !== node))
    const spans = others.map((t) => ({ start: t.getBoundingClientRect().left, end: t.getBoundingClientRect().right }))
    const slot = slotAmong(spans, e.clientX)
    const to = dropIndex(app.tabs, group ? nodesIn(group) : [node], others.map((t) => t.dataset.tab ?? ''), slot)
    // Over a chip, a tab is put in its group; a group is not dropped on another one.
    const into = group ? undefined : [...strip.querySelectorAll<HTMLElement>('[data-chip]')].find((c) => { const r = c.getBoundingClientRect(); return e.clientX >= r.left && e.clientX <= r.right && c.dataset.chip !== app.tabs.find((t) => t.node === node)?.group })?.dataset.chip
    // Over a tab of a group, a tab joins that group at the place it would land (also at the group's edges).
    const over = group ? undefined : others.find((t) => { const r = t.getBoundingClientRect(); return e.clientX >= r.left && e.clientX <= r.right })
    const join = into ? undefined : app.tabs.find((t) => t.node === over?.dataset.tab)?.group
    // A tab of a group dropped on a tab of no group is out of its group, also at the group's edge, where the place alone would keep it in.
    const out = !!app.tabs.find((t) => t.node === node)?.group && !!over && !into && !join
    tabDrag = { ...tabDrag, active: true, x: e.clientX, y: e.clientY, slot, to, into, join, out, markX: markerAt(spans, slot, strip.getBoundingClientRect().left) }
  }

  // The tabs scroll sideways when there are more than fit. A tab opened or picked elsewhere (the
  // sidebar, a menu) is scrolled into view: it opened past the edge, out of sight, and it seemed
  // that no tab had opened.
  // A new tab grows in from nothing (the `room` transition), so where it ends is not where it starts: the strip is
  // kept on it for as long as it changes size, and once more when its growth ends. The watch is let go then, not after a
  // fixed time: a busy window draws the growth slowly, and a timer would end it before the tab had reached its size.
  // Before: it was scrolled to once, while still a few pixels wide, and then grew out of sight past the edge.
  let overflow = $state({ left: false, right: false })
  function measureOverflow() {
    if (!strip) return
    overflow = { left: strip.scrollLeft > 0, right: strip.scrollLeft + strip.clientWidth < strip.scrollWidth - 1 }
  }
  function revealActive() {
    strip?.querySelector<HTMLElement>('[data-tab].active')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    measureOverflow()
  }
  const FOLLOW_CEILING_MS = 5000 // only so a tab that never finishes growing cannot be watched for ever
  let stopFollowing = () => {}
  function followActive() {
    stopFollowing()
    const tab = strip?.querySelector<HTMLElement>('[data-tab].active')
    if (!tab || !tab.hasAttribute('data-moving') || typeof ResizeObserver === 'undefined') return // not growing: nothing to follow
    const watch = new ResizeObserver(revealActive)
    const timer = setTimeout(() => stopFollowing(), FOLLOW_CEILING_MS)
    const done = () => {
      revealActive()
      stopFollowing()
    }
    stopFollowing = () => {
      clearTimeout(timer)
      watch.disconnect()
      tab.removeEventListener('introend', done)
      stopFollowing = () => {}
    }
    watch.observe(tab)
    tab.addEventListener('introend', done, { once: true })
  }
  $effect(() => {
    void app.active
    void app.tabs.length
    tick().then(() => {
      revealActive()
      followActive()
    })
    return () => stopFollowing()
  })
  // A mouse wheel turns vertically; over the tabs it scrolls them sideways.
  function stripWheel(e: WheelEvent) {
    if (!strip || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return
    strip.scrollLeft += e.deltaY
    e.preventDefault()
  }

  // The strip is one tab stop (the tab in front, or the one with focus); the arrows, Home and End move focus and Enter or
  // Space choose, as a click does. Delete closes the tab in focus. Ctrl+W is the menu's, not handled here.
  let focusedTab = $state<string | null>(null)
  const stop = $derived(tabStop(shown, focusedTab, app.active))
  const tabOf = (el: EventTarget | null) => (el as HTMLElement | null)?.closest<HTMLElement>('[data-tab]')?.dataset.tab ?? null
  const focusTab = (node: string) => strip?.querySelector<HTMLElement>(`[data-tab="${CSS.escape(node)}"] .name`)?.focus()
  function stripKeys(e: KeyboardEvent) {
    const nodes = shown
    const node = tabOf(e.target)
    const act = stripKey(e.key, node === null ? -1 : nodes.indexOf(node), nodes.length, { ctrl: e.ctrlKey, alt: e.altKey, meta: e.metaKey, shift: e.shiftKey })
    if (!act || node === null) return
    e.preventDefault()
    if (act.kind === 'focus') return focusTab(nodes[act.index])
    // A tab with unsaved edits asks first, and the question has the focus; a clean one passes focus to its neighbour.
    const next = afterClose(act.index, nodes.length)
    if (next !== null && !app.isDirty(node)) focusTab(nodes[next])
    void app.requestClose(node)
  }
  function stripFocusOut(e: FocusEvent) {
    if (!strip?.contains(e.relatedTarget as Node | null)) focusedTab = null
  }

  const nodesIn = (id: string) => app.tabs.filter((t) => t.group === id).map((t) => t.node)

  function tabUp() {
    if (tabDrag?.active) {
      if (tabDrag.group) app.dropGroup(tabDrag.group, tabDrag.to)
      else if (tabDrag.into) app.addToGroup(tabDrag.node, tabDrag.into)
      else app.dropTab(tabDrag.node, tabDrag.to, tabDrag.slot >= shown.filter((n) => n !== tabDrag!.node).length, tabDrag.join ?? '', !!tabDrag.out)
    }
    dragged = !!tabDrag?.active
    tabDrag = null
    window.removeEventListener('pointermove', tabMove)
    window.removeEventListener('pointerup', tabUp)
    window.removeEventListener('pointercancel', tabUp)
  }
</script>

<!-- A screen that is not on the first paint is its own chunk; this shows for the moment it takes to load. -->
{#snippet loading()}
  <div class="opening" role="status" aria-busy="true"><span>Loading…</span></div>
{/snippet}

<svelte:window onpagehide={() => { saveTabs.flush(); saveGroups.flush() }} onpaste={onWindowPaste} />

<div class="shell">
<div class="mid">
  {#if collapsed}
    <Rail width={sidebarWidth} onexpand={() => ((collapsed = false), (autoFolded = false))} onpin={pinOpen} />
  {:else}
    <div class="side" in:drawer out:tuck>
      <Sidebar width={sidebarWidth} onfold={fold} note={told ? BACK_NOTE : ''} onkeepopen={() => ((told = false), app.setSidebarMode('open'))} onhidenote={() => (told = false)} />
      <Splitter name="sidebar" side="left" min={200} max={520} bind:width={sidebarWidth} oncollapse={fold} />
    </div>
  {/if}
  <section class:folded={collapsed}>
    <Busy />
    <Announcements />
    <nav class="tabs">
      <!-- With the sidebar folded, Home is the top of the rail instead. -->
      {#if !collapsed}
        <button class="home" class:on={app.active === 'screen:home'} title="Home" aria-label="Home" aria-current={app.active === 'screen:home' ? 'page' : undefined} onpointerdown={(e) => e.stopPropagation()} onclick={() => app.openScreen('screen:home', 'Home')}><Logo size={22} /></button>
      {/if}
      <div class="strip" role="tablist" tabindex="-1" aria-label="Open tabs" class:fade-left={overflow.left} class:fade-right={overflow.right} bind:this={strip} use:reorders onscroll={measureOverflow} onwheel={stripWheel} onkeydown={stripKeys} onfocusin={(e) => (focusedTab = tabOf(e.target))} onfocusout={stripFocusOut}>
        {#each bar as item (item.kind === 'chip' ? `chip:${item.group.id}` : item.tab.node)}
          {#if item.kind === 'chip'}
            <TabGroupChip group={item.group} count={item.count} target={tabDrag?.active && (tabDrag.into === item.group.id || tabDrag.join === item.group.id)} ontoggle={() => { if (!dragged) app.setGroup(item.group.id, { collapsed: !item.group.collapsed }) }} oncontextmenu={(e) => chipMenu(e, item.group.id)} onpointerdown={(e) => tabDown(e, '', item.group.id)} />
          {:else}
          {@const t = item.tab}
          {@const verb = t.kind === 'flow' ? 'FLOW' : app.requests[t.node]?.verb || app.find(t.node)?.method || ''}
          {@const live = t.node === runnerScreen.id && runner.running ? 'running' : tabLive(t.node, app.lives, app.flows)}
          <div
            class="tab"
            class:active={t.node === app.active}
            class:grouped={!!item.group}
            style:--grp={item.group ? (envSwatch(item.group.colour) ?? 'var(--muted)') : undefined}
            class:dragging={tabDrag?.active && (tabDrag.group ? tabDrag.group === t.group : tabDrag.node === t.node)}
            data-tab={t.node}
            role="presentation"
            in:room={{ quiet: !app.restored }}
            out:room
            onpointerdown={(e) => tabDown(e, t.node)}
            oncontextmenu={(e) => tabMenu(e, t.node)}
          >
            <button class="name" role="tab" aria-selected={t.node === app.active} aria-controls={t.node === app.active ? 'doc-body' : undefined} tabindex={t.node === stop ? 0 : -1} title={app.find(t.node)?.label ?? t.label} onclick={() => { if (!dragged) app.active = t.node; dragged = false }}>
              <span class="dirty" class:on={app.isDirty(t.node)}>●</span>
              <span class="lead" style:color={tabToneOf(t.node)}>
                {#if verb}<Verb {verb} pill={false} short />{:else if tabIconOf(t.node)}<Icon name={tabIconOf(t.node)!} size="sm" />{/if}
                <!-- A badge on the verb, so a connection opening moves nothing. Only while it is live does it pulse. -->
                {#if live}<span class="livedot" aria-hidden="true"></span>{/if}
              </span>
              <span class="title">{app.find(t.node)?.label ?? t.label}</span>{#if live}<span class="sr-only">, {tabLiveWords(live)}</span>{/if}
            </button>
            <span class="x"><IconButton icon="close" size="xs" label="Close {app.find(t.node)?.label ?? t.label}" tabindex={-1} onclick={() => app.requestClose(t.node)} /></span>
          </div>
          {/if}
        {/each}
      </div>
      {#if tabDrag?.active}
        {@const t = app.tabs.find((x) => x.node === tabDrag!.node)}
        {@const strip0 = strip?.getBoundingClientRect()}
        <div class="dropmark" class:hidden={!!tabDrag.into} style:left={`${tabDrag.markX}px`} style:top={`${strip0?.top ?? 0}px`} style:height={`${strip0?.height ?? 0}px`} aria-hidden="true"><span>Drop here</span></div>
        <div class="ghost" style:left={`${tabDrag.x + 12}px`} style:top={`${tabDrag.y + 10}px`} aria-hidden="true">
          {#if tabIconOf(tabDrag.node)}<span class="lead" style:color={tabToneOf(tabDrag.node)}><Icon name={tabIconOf(tabDrag.node)!} size="sm" /></span>{/if}
          {tabDrag.group ? (app.groups.find((g) => g.id === tabDrag!.group)?.name || 'Group') : (app.find(tabDrag.node)?.label ?? t?.label)}
        </div>
      {/if}
      <div class="fixed">
        <button class="plus" title="New…" aria-label="New" onpointerdown={(e) => e.stopPropagation()} onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); ui.openMenu(r.left, r.bottom + 4, newMenu()) }}><Icon name="plus" /></button>
        {#if app.tree}
          <!-- Always shown, even with no environments yet: it is where a new user learns they need one. -->
          <button class="envsel" class:none={!app.tree.selected} class:wanted={!app.tree.selected && app.envWanted} class:tinted={!!selectedSwatch} style:--env={selectedSwatch} title="Environment: where {'{{env.…}}'} values come from" aria-label="Environment: {app.tree.selected || 'none'}" aria-haspopup="dialog"
            onpointerdown={(e) => e.stopPropagation()} onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); envPicker = { x: r.right, y: r.bottom + 4 } }}>
            <span class="envdot" aria-hidden="true"></span>
            <span class="envname">{app.tree.selected || 'No environment'}</span>
            <svg class="envchev" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
          </button>
        {/if}
        <WindowControls />
      </div>
    </nav>
    {#if band}<div class="envband" style:--env={band} role="presentation" title="The environment in use is tinted"></div>{/if}
    <!-- Below the tab strip, not above it: the window's top 40 points are its (invisible) title bar. -->
    <EnvOffers />
    <RecordBar />
    <main class="body" id="doc-body">
      {#key tab?.node}
      <svelte:boundary onerror={(e) => console.error('a tab failed to display', e)}>
      {#if tab && tab.kind === 'flow' && app.flows[tab.node]}
        {#key tab.node}
          <!-- The flow editor (the canvas, the step editors) is read only when a flow is opened, as the screens are. -->
          {#await import('./components/flow/FlowEditor.svelte')}{@render loading()}{:then m}<m.default view={app.flows[tab.node]} />{/await}
        {/key}
      {:else if tab && tab.kind === 'request' && app.requests[tab.node]}
        {#key tab.node}
          {#await import('./components/request/RequestEditor.svelte')}{@render loading()}{:then m}<m.default view={app.requests[tab.node]} />{/await}
        {/key}
      {:else if tab && tab.kind === 'hooks' && app.hooks[tab.node.slice(6)]}
        {#key tab.node}
          {#await import('./components/request/HooksEditor.svelte')}{@render loading()}{:then m}<m.default view={app.hooks[tab.node.slice(6)]} />{/await}
        {/key}
      {:else if tab && tab.kind === 'environment' && app.envs[tab.node]}
        {#key tab.node}
          {#await import('./components/env/EnvEditor.svelte')}{@render loading()}{:then m}<m.default view={app.envs[tab.node]} />{/await}
        {/key}
      {:else if tab && tab.node === 'screen:home'}
        <HomeScreen />
      {:else if tab && tab.node === 'screen:welcome'}
        <WelcomeScreen />
      {:else if tab && tab.node === 'screen:about'}
        {#await import('./components/screens/AboutScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:telemetry'}
        {#await import('./components/screens/TelemetryScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:decoder'}
        {#await import('./components/screens/DecoderScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:har'}
        {#await import('./components/screens/HarScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:compare'}
        {#await import('./components/screens/CompareScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:security'}
        {#await import('./components/screens/SecurityScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:webhooks'}
        {#await import('./components/screens/WebhooksScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:database'}
        {#await import('./components/screens/DatabaseScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:tracing'}
        {#await import('./components/screens/TracingScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:settings'}
        {#await import('./components/screens/SettingsScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:secrets'}
        {#await import('./components/screens/SecretsScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:auths'}
        {#await import('./components/screens/AuthsScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:workbench'}
        {#await import('./components/screens/WorkbenchScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:ledger'}
        {#await import('./components/screens/LedgerScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:destinations'}
        {#await import('./components/screens/DestinationsScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:connections'}
        {#await import('./components/screens/ConnectionsScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:blueprints'}
        {#await import('./components/screens/BlueprintsScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:trash'}
        {#await import('./components/screens/TrashScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:envmanage'}
        {#await import('./components/screens/EnvManageScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:envcompare'}
        {#await import('./components/screens/EnvCompareScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:checks'}
        {#await import('./components/screens/ChecksScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && notebookOf(tab.node)}
        {#key tab.node}{#await import('./components/notebooks/NotebookScreen.svelte')}{@render loading()}{:then m}<m.default node={tab.node} />{/await}{/key}
      {:else if tab && changesCollection(tab.node)}
        {#key tab.node}{#await import('./components/screens/ChangesScreen.svelte')}{@render loading()}{:then m}<m.default node={tab.node} />{/await}{/key}
      {:else if tab && pageCollection(tab.node)}
        {#key tab.node}{#await import('./components/screens/CollectionScreen.svelte')}{@render loading()}{:then m}<m.default node={tab.node} />{/await}{/key}
      {:else if tab && tab.node === runnerScreen.id}
        {#await import('./components/screens/RunnerScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:replayer'}
        {#await import('./components/screens/ReplayerScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:record'}
        {#await import('./components/screens/RecordScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:schedules'}
        {#await import('./components/screens/SchedulesScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:import'}
        {#await import('./components/screens/ImportScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab && tab.node === 'screen:manager'}
        {#await import('./components/screens/ManagerScreen.svelte')}{@render loading()}{:then m}<m.default />{/await}
      {:else if tab}
        <div class="empty" role="status"><strong>{tab.label}</strong> cannot be shown in this window.<br /><Button small onclick={() => app.requestClose(tab.node)}>Close tab</Button></div>
      {:else if !app.restored}
        <div class="opening" role="status" aria-busy="true"><Logo size={48} /><span>Opening your workspace…</span></div>
      {:else}
        <div class="watermark">
          <Logo size={56} />
          <p>Open a request or a flow from the sidebar.</p>
          <dl>{#each watermarkHints(isMac()) as h (h.keys)}<dt>{h.label}</dt><dd><kbd>{h.keys}</kbd></dd>{/each}</dl>
        </div>
      {/if}
      {#snippet failed(error, reset)}
        <div class="crashed" role="alert">
          <p><strong>This tab failed to display.</strong> Your files on disk are not affected.</p>
          <div class="row">
            <Button onclick={() => tab && app.requestClose(tab.node)}>Close tab</Button>
            <Button onclick={reset}>Try again</Button>
            <Button onclick={() => void copy(crashDetails(error, tab?.label ?? ''), 'the details')}>Copy details</Button>
          </div>
        </div>
      {/snippet}
      </svelte:boundary>
      {/key}
      {#if app.error}<p class="err" role="alert">{app.error}<Button small variant="ghost" onclick={() => (app.error = '')}>Dismiss</Button></p>{/if}
    </main>
  </section>
</div>
<Footer {hub} />
</div>
{#if envPicker && app.tree}
  <EnvPicker x={envPicker.x} y={envPicker.y} names={app.tree.environments} serves={app.envFor} colours={app.tree.envColours ?? {}} selected={app.tree.selected} pinned={app.envPins[app.activeCollection] ?? ''} collection={app.activeCollectionLabel}
    onselect={(n) => app.selectEnvironment(n)} onopen={openEnvironment} onpin={(n) => app.pinEnvironment(n)} onunpin={() => app.unpinEnvironment()} onnew={promptNewEnvironment}
    onmanage={() => app.openScreen('screen:envmanage', 'Manage environments')} oncompare={() => app.openScreen('screen:envcompare', 'Compare environments')} onclose={() => (envPicker = null)} />
{/if}
<Overlays />
<PasteOffer />

<style>
  /* The frame (sidebar, tab strip, footer) is one background and the work is a surface laid on it (.body).
     Before: every part was a near-identical grey split by hairlines, so nothing read as the place to work. */
  .shell {
    display: flex; flex-direction: column; height: 100%; background: radial-gradient(900px 520px at 6% -12%, var(--glow-a), transparent 62%), radial-gradient(720px 440px at 100% 112%, var(--glow-b), transparent 62%), var(--chrome);
  }
  .crashed { margin: var(--sp-4); padding: var(--sp-3) var(--sp-4); border: 1px solid color-mix(in srgb, var(--fail) 45%, var(--line)); border-radius: var(--r-lg); background: color-mix(in srgb, var(--fail) 8%, transparent); }
  .crashed p { margin: 0 0 var(--sp-2); }
  .crashed .row { display: flex; gap: var(--sp-2); }
  /* The sidebar and the work side by side, and the footer across both. */
  .mid { position: relative; flex: 1; min-height: 0; display: flex; }
  .side { flex: none; display: flex; min-height: 0; }
  section { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  /* The window's buttons sit over the top-left corner, which the rail is too narrow to clear. */
  .folded .tabs { padding-left: calc(var(--sp-8) + var(--sp-4)); }
  .tabs {
    height: 44px;
    flex: none;
    display: flex;
    align-items: center;
    --wails-draggable: drag;
  }
  .envband { height: 2px; flex: none; margin: calc(var(--sp-1) * -1) var(--sp-5) var(--sp-0-5) var(--sp-3); border-radius: var(--r-pill); background: var(--env); }
  /* The way back to Home, ahead of the tabs and outside their scrolling strip, so it is always there. */
  .home { flex: none; align-self: center; --wails-draggable: no-drag; margin: 0 0 0 var(--sp-2); padding: var(--sp-1); display: grid; place-items: center; background: none; border: 0; border-radius: var(--r-md); opacity: 0.85; }
  .home:hover { background: var(--tint-hover); opacity: 1; }
  .home.on { background: var(--tint-sel); opacity: 1; }
  .strip { flex: 1; min-width: 0; display: flex; align-items: center; gap: var(--sp-1); padding: 0 var(--sp-2) 0 var(--sp-1); overflow-x: auto; scrollbar-width: none; align-self: stretch; }
  .strip::-webkit-scrollbar { display: none; }
  /* A soft edge where more tabs are scrolled out of sight. A mask reads only alpha, so black is opaque, not a colour. */
  .strip.fade-right { mask-image: linear-gradient(to right, black calc(100% - 32px), transparent); }
  .strip.fade-left { mask-image: linear-gradient(to left, black calc(100% - 32px), transparent); }
  .strip.fade-left.fade-right { mask-image: linear-gradient(to right, transparent, black 32px, black calc(100% - 32px), transparent); }
  .tab {
    flex: none;
    display: flex;
    align-items: center;
    max-width: 240px;
    border: 1px solid transparent;
    border-radius: var(--r-md);
    --wails-draggable: no-drag;
    transition: background-color var(--t-fast) var(--ease-out);
  }
  .tab.dragging { opacity: 0.35; cursor: grabbing; }
  /* A tab of a group wears its colour along the foot, as the chip wears it all round. */
  .tab.grouped { box-shadow: inset 0 -2px 0 var(--grp); }
  .tab.active.grouped { box-shadow: inset 0 -2px 0 var(--grp), var(--shadow-soft); }
  .dropmark.hidden { display: none; }
  .ghost {
    position: fixed; z-index: var(--z-drag); pointer-events: none; display: flex; align-items: center; gap: var(--sp-1-5); padding: var(--sp-1-5) var(--sp-3);
    background: var(--raised); color: var(--text); border: 1px solid var(--accent); border-radius: var(--r-md); box-shadow: var(--shadow); white-space: nowrap;
  }
  .dropmark { position: fixed; z-index: var(--z-drag-mark); width: 2px; margin-left: -1px; background: var(--accent); border-radius: 1px; pointer-events: none; }
  .dropmark span {
    /* Left of the marker: the ghost trails the pointer to the right and hid a centred label. */
    position: absolute; top: 100%; right: 0; transform: translate(-4px, 4px); padding: 1px var(--sp-1-5); white-space: nowrap;
    font-size: var(--fs-sm); color: var(--on-accent); background: var(--accent); border-radius: var(--r-sm);
  }
  /* A tab that is opening keeps its title at full size while its width grows, so the text does not re-flow. */
  .tab:global([data-moving]) .name { flex-shrink: 0; }
  .tab:hover { background: var(--tint-hover); }
  .tab.active { background: var(--bg); border-color: var(--line); box-shadow: var(--shadow-soft); }
  .tab button { background: none; border: 0; color: var(--text); font: inherit; }
  .tab .name { display: flex; align-items: center; gap: var(--sp-1-5); padding: var(--sp-1-5) var(--sp-1-5) var(--sp-1-5) var(--sp-2); min-width: 0; }
  .tab:not(.active) .name { color: var(--muted); }
  .lead { position: relative; display: inline-flex; align-items: center; }
  /* A green dot on the corner of a tab with a live connection or a running flow. The ring around it is the tab's own
     background, and the halo is a copy of it that grows and fades (transform and opacity only). It loops because the
     thing it marks is still going on; under reduced motion app.css makes it run once, so a still dot is left. */
  .livedot { --ring: var(--chrome); position: absolute; top: -3px; right: -5px; width: 6px; height: 6px; border-radius: 50%; background: var(--ok); box-shadow: 0 0 0 1.5px var(--ring); }
  .tab.active .livedot { --ring: var(--bg); }
  .livedot::after { content: ''; position: absolute; inset: 0; border-radius: 50%; background: var(--ok); animation: livepulse 1.8s var(--ease-out) infinite; }
  @keyframes livepulse { from { transform: scale(1); opacity: 0.6; } to { transform: scale(3); opacity: 0; } }
  .tab .title { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* The edited dot's room is always kept, so editing never resizes a tab. */
  .dirty { width: 8px; font-size: var(--fs-sm); color: var(--dirty); visibility: hidden; }
  .dirty.on { visibility: visible; }
  /* Close shows on the open tab, under the pointer and with the keyboard in the tab; its room is always kept, so
     pointing at a tab never resizes it. Before: every tab drew its own cross. */
  .tab .x { display: flex; padding-right: var(--sp-1); opacity: 0; }
  .tab.active .x, .tab:hover .x, .tab:focus-within .x { opacity: 1; }
  @media (hover: none) { .tab .x { opacity: 1; } }
  .fixed { flex: none; display: flex; align-items: center; gap: var(--sp-1-5); padding: 0 var(--sp-2-5) 0 var(--sp-1-5); --wails-draggable: no-drag; }
  .plus { background: none; border: 1px solid var(--line); border-radius: var(--r-md); color: var(--muted); padding: var(--sp-1) var(--sp-1-5); display: grid; place-items: center; }
  .plus:hover { color: var(--text); border-color: var(--accent); }
  .envsel.tinted { background: color-mix(in srgb, var(--env) 30%, var(--bg)); border-color: var(--env); }
  /* No environment: the edge is dashed, as a value with nothing behind it is (the missing-variable chip) and as a step left out is, on a light grey fill.
     It turns light yellow and amber only where one is wanted, so a request with no {{env.…}} values is not nagged. */
  .envsel.none { border-style: dashed; border-color: color-mix(in srgb, var(--muted) 55%, var(--line)); background: color-mix(in srgb, var(--muted) 16%, var(--bg)); }
  .envsel.wanted { color: var(--warn); border-color: color-mix(in srgb, var(--warn) 70%, var(--line)); background: color-mix(in srgb, var(--warn) 16%, var(--bg)); }
  .envsel { display: flex; align-items: center; gap: var(--sp-1-5); background: var(--bg); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-pill); font: inherit; padding: var(--sp-1) var(--sp-2) var(--sp-1) var(--sp-2-5); max-width: 180px; }
  .envdot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--env, var(--muted)); }
  .envsel.wanted .envdot { background: var(--warn); }
  .envname { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .envchev { flex: none; color: var(--muted); }
  .body { flex: 1; min-height: 0; position: relative; overflow: hidden; margin: 0 var(--sp-2) var(--sp-2) var(--sp-1); background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-xl); box-shadow: var(--card-shadow); }
  .empty { color: var(--muted); text-align: center; margin-top: 20vh; }
  .watermark { display: flex; flex-direction: column; align-items: center; gap: var(--sp-2); margin-top: 16vh; color: var(--muted); }
  .watermark :global(svg) { opacity: 0.5; }
  .watermark p { margin: 0 0 var(--sp-3); }
  .watermark dl { display: grid; grid-template-columns: auto auto; gap: var(--sp-1) var(--sp-4); margin: 0; font-size: var(--fs-sm); }
  .watermark dt { text-align: right; }
  .watermark dd { margin: 0; }
  .watermark kbd { font-family: var(--mono); padding: 1px var(--sp-1-5); border-radius: var(--r-sm); box-shadow: inset 0 0 0 1px var(--line); }
  .opening { display: flex; flex-direction: column; align-items: center; gap: var(--sp-3); margin-top: 20vh; color: var(--muted); }
  .err { position: absolute; left: 16px; bottom: 16px; color: var(--fail-text); display: flex; align-items: center; gap: var(--sp-2); }
</style>
