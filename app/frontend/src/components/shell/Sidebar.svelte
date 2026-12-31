<script lang="ts">
  import EmptyState from '../display/EmptyState.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { rowFor, typeAhead, typedChar, JUMP_DELAY_MS } from '$lib/keys/typeahead'
  import { debounced } from '$lib/app/debounce'
  import { isMac } from '$lib/menu/commands'
  import { isEnter } from '$lib/keys/enterkey'
  import { onMount, tick } from 'svelte'
  import { on } from '$lib/app/bus'
  import { clamp } from '$lib/format/clamp'
  import { markableRows, rangeBetween, tabStop, treeKeyAction } from '$lib/tree/treekeys'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { rowMenu } from '$lib/menu/menus'
  import { hasCollections, tryExample } from '$lib/home/example'
  import { errorText } from '$lib/app/errors'
  import { WorkspaceListService, WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { WorkspaceItem } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models.js'
  import { confirmSwitch, newWorkspace } from '$lib/workspaces/switching'
  import TreeItem from './TreeItem.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import Icon from '../display/Icon.svelte'
  import ToolsList from './ToolsList.svelte'
  import NotebooksList from '../notebooks/NotebooksList.svelte'
  import { notebooks } from '$lib/notebooks/notebooks.svelte'
  import MainMenuButton from './MainMenuButton.svelte'
  import { screens } from '$lib/app/screens'
  import type { TreeNode } from '$lib/app/types'
  import type { RailGroup } from '$lib/tree/railgroups'
  import { filterTree, firstLeaf } from '$lib/tree/treefilter'
  import { filterChoices, filterTerms } from '$lib/tree/sidefilter'
  import { areaTitle, railTools, toolGroups } from '$lib/tree/railtools'
  import { SECTIONS, countLeaves, leavesOf, loadTab, loadView, saveTab, saveView, sectionRoots, sectionsFor, type PanelTab, type ViewMode } from '$lib/tree/sidebarview'
  import IconButton from '../ui/IconButton.svelte'
  import Button from '../ui/Button.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import SidebarSection from './SidebarSection.svelte'
  import SidebarFilter from './SidebarFilter.svelte'
  import HoverCard from '../display/HoverCard.svelte'
  import WorkspaceAvatar from '../display/WorkspaceAvatar.svelte'
  import { workspaceSeed } from '$lib/workspaces/persona'
  import { avatars } from '$lib/workspaces/avatar.svelte'
  import { hover } from '$lib/tree/hovercard.svelte'

  // peek: shown floating from the rail, with a Pin open button; otherwise it has the fold button.
  // group: when shown from a rail icon, the part of the tree that icon stands for.
  let { width, peek = false, group = '', onpin, onfold, note = '', onkeepopen, onhidenote }: { width: number; peek?: boolean; group?: RailGroup | ''; onpin?: () => void; onfold?: () => void; /** A quiet line at the foot: what the sidebar did by itself, with a way to stop it. */ note?: string; onkeepopen?: () => void; onhidenote?: () => void } = $props()

  // "Jump to…" narrows the tree to the rows that match, with the groups leading to them.
  let query = $state('')
  let jumpField = $state<HTMLInputElement>()
  // The field is behind the search button, to leave the room to the list; it is there while something is typed in it, and when the
  // floating panel of the folded rail shows it. Ctrl+K (Find in the sidebar) opens it.
  let jumpOpen = $state(false)
  const showJump = $derived(jumpOpen || !!query)
  function toggleJump() {
    if (showJump) {
      query = ''
      jumpOpen = false
    } else {
      jumpOpen = true
      tick().then(() => jumpField?.focus())
    }
  }
  // Cmd/Ctrl+K focuses the field of the sidebar that is open. The peeking one (floating from the rail) is focused
  // by Rail, which opens it first; only a request made since this sidebar appeared counts.
  onMount(() => notebooks.start())
  onMount(() =>
    on('jump', () => {
      if (peek) return
      jumpOpen = true
      tick().then(() => (jumpField?.focus(), jumpField?.select()))
    }),
  )
  // The tree filters 80 ms after the last keystroke, not on each one: in a collection of thousands of rows every
  // letter re-walked the whole tree. Emptying the field and Enter do not wait.
  let filterQuery = $state('')
  const settle = debounced((q: string) => (filterQuery = q), JUMP_DELAY_MS)
  $effect(() => {
    if (query) settle(query)
    else {
      settle.cancel()
      filterQuery = ''
    }
  })
  // The tree is shown as sections (Requests, Flows, Environments) and as a tree or a list; the tab says whether it is all of
  // them or only what was opened lately. The choices are kept for the next start.
  let view = $state<ViewMode>(loadView(safeStore()))
  let tab = $state<PanelTab>(loadTab(safeStore()))
  function safeStore() {
    try {
      return localStorage
    } catch {
      return { getItem: () => null, setItem: () => {} }
    }
  }
  const pickView = (v: ViewMode) => ((view = v), saveView(safeStore(), v))
  const pickTab = (t: string) => ((tab = t as PanelTab), saveTab(safeStore(), tab))
  // A rail icon that shows the sidebar floating stands for one part of it: no tabs there, and only that section.
  const whole = $derived(!group)
  const recentTab = $derived(whole && tab === 'recent')

  const problemRows = $derived(new Set(app.panels.problems.flatMap((p) => (p.node ? [p.node] : []))))
  const filtered = $derived(filterTree(app.tree?.roots ?? [], filterQuery, { problems: problemRows }))
  const searching = $derived(!!filterQuery.trim())
  const { settings } = railTools()
  // The notebooks are listed by their own service, not the tree; a search narrows them by name.
  const notebookCount = $derived(notebooks.view.scopes.reduce((n, c) => n + c.notebooks.filter((x) => !filterQuery.trim() || x.name.toLowerCase().includes(filterQuery.trim().toLowerCase())).length, 0))
  const toolCount = $derived(toolGroups(app.advanced).reduce((n, g) => n + g.tools.length, 0))
  const sections = $derived(
    sectionsFor(group).map((id) => {
      const meta = SECTIONS.find((s) => s.id === id)!
      const roots = sectionRoots(filtered, id, app.sidebar.favourites, !searching)
      return { ...meta, roots, count: id === 'tools' ? (searching ? 0 : toolCount) : id === 'notebooks' ? notebookCount : countLeaves(roots) }
    }),
  )
  // The sections on show: while searching, one with nothing to show is left out. The tools have a box of their own under
  // the list. Before: they were its last section, so opening them squeezed Requests and Flows into cut-off slivers.
  const shown = $derived(sections.filter((s) => s.id !== 'tools' && (!searching || s.count > 0)))
  const tools = $derived(sections.find((s) => s.id === 'tools' && !searching))
  // Recent: the rows opened last that are still in the tree, narrowed by the field like the rest.
  const recent = $derived(filterTree(app.sidebar.recent.flatMap((r) => app.find(r.id) ?? []), filterQuery, { problems: problemRows }))
  const shownRoots = $derived(recentTab ? recent : sections.flatMap((s) => s.roots))
  const noMatches = $derived(searching && shownRoots.length === 0)
  const listed = $derived(view === 'list')

  // The filter popover (type, status, tag, collection, problems) writes `type:grpc status:review …` into the field.
  let filterOpen = $state(false)
  let filterAt = $state({ x: 0, y: 0 })
  const choices = $derived(filterOpen ? filterChoices(app.tree?.roots ?? []) : { statuses: [], tags: [], types: [], collections: [] })
  const filtersOn = $derived(filterTerms(query).length > 0)
  function openFilter(e: MouseEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    filterAt = { x: r.right, y: r.bottom }
    filterOpen = !filterOpen
  }
  const clearRecent = () => WorkspaceService.ClearRecent().catch(fail)

  // Enter opens the first hit, the down arrow moves into the list, Escape empties the field.
  function jumpKeys(e: KeyboardEvent) {
    if (e.key === 'Escape' && query) query = ''
    else if (isEnter(e)) {
      settle.flush()
      const hit = firstLeaf(shownRoots)
      if (hit) app.open(hit)
    } else if (e.key === 'ArrowDown') (e.currentTarget as HTMLElement).closest('aside')?.querySelector<HTMLButtonElement>('.tree .row')?.focus()
    else return
    e.preventDefault()
  }

  const rowsOf = (s: { id: string; roots: Parameters<typeof leavesOf>[0] }) => (listed || s.id === 'environments' ? leavesOf(s.roots) : s.roots)
  let typing = { buffer: '', at: -Infinity }
  // Arrow keys walk the visible rows; right and left open and close a group.
  // The section headings are in the arrow order with the rows; Right and Left on one unfold and fold it, as on a group.
  const stopsOf = (tree: HTMLElement) => [...tree.querySelectorAll<HTMLButtonElement>('[data-tree-stop]')]
  function treeKeys(e: KeyboardEvent) {
    const rows = stopsOf(e.currentTarget as HTMLElement)
    const i = rows.indexOf(document.activeElement as HTMLButtonElement)
    if (i < 0) return
    const open = rows[i].getAttribute('aria-expanded')
    // Shift+Arrow moves and marks the rows it passes; the row keeps the mark that Space gave it.
    const action = treeKeyAction(e)
    if (action === 'mark-up' || action === 'mark-down') {
      const to = rows[clamp(i + (action === 'mark-up' ? -1 : 1), 0, rows.length - 1)]
      const id = to.dataset.treeRow
      if (id && to.hasAttribute('data-markable')) {
        app.markAnchor = app.markAnchor || (rows[i].dataset.treeRow ?? '')
        app.marked = rangeBetween(markableRows(), app.markAnchor, id)
      }
      to.focus()
      e.preventDefault()
      return
    }
    if (e.altKey || e.shiftKey) return
    // Home, End and the start of a name; the buffer of typed letters empties after a short pause.
    const ch = typedChar(e)
    if (ch) typing = typeAhead(typing, ch, e.timeStamp)
    const jump = e.key === 'Home' || e.key === 'End' || ch ? rowFor(rows.map((r) => (r.querySelector('.label') ?? r.querySelector('.title'))?.textContent ?? ''), i, e.key, ch ? typing.buffer : '') : -1
    if (jump >= 0) rows[jump].focus()
    else if (e.key === 'Home' || e.key === 'End' || ch) return
    else if (e.key === 'ArrowDown') rows[Math.min(i + 1, rows.length - 1)].focus()
    else if (e.key === 'ArrowUp') rows[Math.max(i - 1, 0)].focus()
    else if (e.key === 'ArrowRight' && open === 'false') rows[i].click()
    else if (e.key === 'ArrowLeft' && open === 'true') rows[i].click()
    else if (e.key === 'Escape' && app.marked.length) app.marked = []
    else return
    e.preventDefault()
  }

  // One row of the tree is a tab stop, the one the focus was last on (else the open row, else the first): Tab goes
  // through the tree in one press and the arrows do the walking. Before: every row was a tab stop.
  let treeEl = $state<HTMLElement>()
  let lastStop = ''
  function syncStops() {
    if (!treeEl) return
    const stops = stopsOf(treeEl)
    const id = (s: HTMLElement) => s.dataset.treeRow ?? 'h:' + (s.querySelector('.title')?.textContent ?? '')
    const at = tabStop(stops.map(id), lastStop, app.active)
    stops.forEach((s, n) => s.tabIndex = n === at ? 0 : -1)
  }
  $effect(() => {
    if (!treeEl) return
    void app.active
    syncStops()
    const watch = new MutationObserver(syncStops)
    watch.observe(treeEl, { childList: true, subtree: true })
    return () => watch.disconnect()
  })
  function treeFocus(e: FocusEvent) {
    const t = (e.target as HTMLElement).closest<HTMLElement>('[data-tree-stop]')
    if (!t) return
    lastStop = t.dataset.treeRow ?? 'h:' + (t.querySelector('.title')?.textContent ?? '')
    syncStops()
  }


  // Marked rows get a bar saying how many, with what applies to all of them: marking was invisible beyond
  // the highlight, so it was not clear it had worked or what to do next.
  const requestRows = $derived.by(() => {
    const out = new Set<string>()
    const walk = (nodes: TreeNode[]) => nodes.forEach((n) => (n.kind === 'request' ? out.add(n.id) : walk(n.children ?? [])))
    walk(app.tree?.roots ?? [])
    return out
  })
  const onlyRequests = $derived(app.marked.every((id) => requestRows.has(id)))
  // What the Go menu offers for the whole set (Delete 3…, New flow from 3 requests) goes on the bar too, and tags and
  // status for the rows that can have them. Before: the bar offered only Move to….
  let setItems = $state<{ label: string; run: () => void }[]>([])
  $effect(() => {
    const ids = [...app.marked]
    if (ids.length < 2) {
      setItems = []
      return
    }
    let stale = false
    void rowMenu(ids[0]).then((items) => {
      if (!stale) setItems = items.filter((i) => /^(Delete|New flow from)/.test(i.label)).map((i) => ({ label: i.label, run: () => void i.run() }))
    })
    return () => (stale = true)
  })
  const taggable = $derived(app.marked.every((id) => ['request', 'flow', 'folder'].includes(app.find(id)?.kind ?? '')))

  // The workspace's name was a label that did nothing; it opens what can be done to the workspace itself.
  let wsOpen = $state(false)
  let wsAt = $state<MenuAt>({ x: 0, y: 0 })
  const fail = (e: unknown) => ui.toast(errorText(e), 'error')
  const renameWorkspace = () =>
    ui.prompt({ title: 'Rename workspace', label: 'Name', initial: app.tree?.name ?? '', done: (name) => WorkspaceService.RenameWorkspace(name).catch(fail) })
  const chooseCharacter = () => ui.persona = { name: workspaceSeed(app.tree?.folder, ''), display: app.tree?.name ?? '', seed: workspaceSeed(app.tree?.folder, app.tree?.name ?? ''), avatar: avatars.open }
  const revealWorkspace = () => WorkspaceService.RevealWorkspace().catch(fail)
  const openSettings = () => app.openScreen('screen:settings', 'Settings')
  // The other workspaces, read each time the menu opens: choosing one switches to it (the app restarts into it).
  let workspaces = $state<WorkspaceItem[]>([])
  const openWorkspaces = () => {
    void WorkspaceListService.List().then((l) => (workspaces = (l ?? []).filter((w) => !w.hidden))).catch(() => (workspaces = []))
  }
  // The open workspace's character: read at the start, and again whenever a choice is saved (the picker does that).
  $effect(() => {
    void avatars.load()
  })
  const workspaceItems = $derived<MenuItem[]>(
    workspaces.map((w, i) => ({ label: w.display, avatar: workspaceSeed(w.path, w.name), avatarId: w.avatar, detail: `${w.collections} ${w.collections === 1 ? 'collection' : 'collections'}`, checked: w.open, heading: i === 0 ? 'Workspaces' : undefined, onselect: () => (w.open ? undefined : confirmSwitch(w)) })),
  )
  const wsItems = $derived<MenuItem[]>([
    ...workspaceItems,
    { label: 'New workspace…', onselect: () => newWorkspace(), separated: workspaceItems.length > 0, title: 'Make a workspace, or manage the ones you have' },
    { label: 'Manage workspaces…', onselect: () => (ui.workspaces = true) },
    { label: 'Rename workspace…', onselect: renameWorkspace, separated: true },
    { label: 'Choose character…', onselect: chooseCharacter, title: 'The little character that stands for this workspace' },
    { label: 'Open folder', onselect: revealWorkspace, disabled: !app.tree?.folder, title: app.tree?.folder },
    { label: 'Settings', onselect: openSettings, separated: true },
  ])
  // Only macOS draws its window buttons over the sidebar's top-left corner (a hidden inset title bar): elsewhere the
  // room kept for them is just empty space before the workspace selector.
  const onMac = isMac()
</script>

{#snippet workspace()}
  <button class="ws" aria-haspopup="menu" aria-expanded={wsOpen} title="Workspace" onclick={(e) => { wsAt = anchorAt(e.currentTarget.getBoundingClientRect(), { gap: -4 }); wsOpen = !wsOpen; if (wsOpen) openWorkspaces() }}>
    <WorkspaceAvatar seed={workspaceSeed(app.tree?.folder, app.tree?.name ?? '')} avatar={avatars.open} size={22} /><span class="wsname">{app.tree?.name ?? ''}</span><span class="caret" aria-hidden="true"><Icon name="chevd" size="xs" /></span>
  </button>
  {#if wsOpen}
    <Menu at={wsAt} minWidth={200} label="Workspace" items={wsItems} onclose={() => (wsOpen = false)} />
  {/if}
{/snippet}

<aside class:peeking={peek} style:width={`${width}px`}>
  <!-- Floating from the folded rail there is no head: the panel starts level with the work card, over nothing of the tab bar. -->
  {#if !peek}
  <div class="head" class:mac={onMac}>
    <MainMenuButton />
    {@render workspace()}
    <!-- The gear is beside the workspace it belongs to, at the right of the head. Floating from the folded rail there is no head, and the
         gear is already on that rail. -->
    {#if settings}
      <span class="cog" class:on={app.active === settings.id}><IconButton icon={settings.icon} size="sm" label={settings.title} hint={areaTitle(settings)} onclick={() => app.openScreen(settings.id, settings.title)} /></span>
    {/if}
  </div>
  {/if}
  <div class="sidecard">
    <!-- Floating from the rail the head is not drawn (it would sit over the tab bar), so the workspace is the first row of the card. -->
    {#if peek}<div class="wsrow">{@render workspace()}</div>{/if}
    <!-- All or Recent as the window's inset switch, and at its right the three things that change what the list shows: search it, how it is laid out. Home and
         New collection are not here: Home is the logo in the tab bar, and New collection is a + on the Requests heading. -->
    <div class="shead">
      {#if whole}
        <Segmented pill inset label="Sidebar" items={[{ id: 'all', label: 'All' }, { id: 'recent', label: 'Recent' }]} value={tab} onpick={pickTab} />
      {/if}
      <span class="views" role="group" aria-label="Show as">
        <span class:on={showJump}><IconButton icon="search" size="sm" label="Search the list" hint="Search the list: type:grpc, tag:x, status:y" aria-pressed={showJump} onclick={toggleJump} /></span>
        {#if whole}<IconButton icon={view === 'tree' ? 'list' : 'tree'} size="sm" label={view === 'tree' ? 'Show as a list' : 'Show as a tree'} hint={view === 'tree' ? 'Show as a list, with where each one lives' : 'Show as a tree'} onclick={() => pickView(view === 'tree' ? 'list' : 'tree')} />{/if}
        <!-- Pin open (floating from the rail) or fold (open): at the right of the row, beside All | Recent. -->
        {#if peek}
          <IconButton icon="pin" size="sm" label="Pin open" hint="Keep the sidebar open for this kind of tab" onclick={(e) => { e.stopPropagation(); onpin?.() }} />
        {:else if onfold}
          <span class="flip"><IconButton icon="chevr" size="sm" label="Fold the sidebar" hint="Fold the sidebar to a rail" onclick={onfold} /></span>
        {/if}
      </span>
    </div>
  {#if showJump}
  <div class="jump">
    <SearchField bind:value={query} bind:el={jumpField} placeholder="Jump to…" label="Jump to a request, flow or environment (type:grpc, tag:x, status:y, in:collection and has:problems narrow it)" onkeydown={jumpKeys} />
    <span class="filterbtn" class:on={filtersOn}>
      <IconButton icon="filter" label="Filter" hint={filtersOn ? 'Filter: some are on' : 'Filter by type, status, tag, collection or problems'} aria-haspopup="dialog" aria-expanded={filterOpen} onclick={openFilter} />
    </span>
    {#if filterOpen}<SidebarFilter bind:query {choices} x={filterAt.x} y={filterAt.y} onclose={() => (filterOpen = false)} />{/if}
  </div>
  {/if}
  <div class="tree" class:last={app.marked.length <= 1} role="tree" aria-label="Requests, flows and environments" aria-multiselectable="true" tabindex="-1" bind:this={treeEl} onfocusin={treeFocus} onkeydown={treeKeys} onscrollcapture={() => hover.leave()}>
    {#if recentTab}
      <div class="scroll">
      <div class="recenthead">
        <span>Recently opened</span>
        {#if app.sidebar.recent.length}<Button variant="link" onclick={clearRecent}>Clear</Button>{/if}
      </div>
      {#each recent as node, i (node.id)}
        <TreeItem {node} depth={0} flat query={filterQuery} pos={i + 1} size={recent.length} />
      {/each}
      {#if !app.sidebar.recent.length}<p class="empty">Requests and flows you open show up here.</p>{/if}
      </div>
    {:else}
      {#if !hasCollections(app.tree?.roots) && !searching}
        <!-- A first run has nothing to open: the sidebar says what to do instead of three empty sections. -->
        <div class="firstrun">
          <EmptyState icon="folder" title="No collection yet" hint="Try the example, make a collection or open an API." compact>
            <Button small variant="primary" onclick={() => void tryExample()}>Try the example</Button>
            <Button small onclick={() => (ui.newCollection = true)}>New collection…</Button>
            <Button small onclick={() => app.openScreen('screen:import', 'Import')}>Import…</Button>
          </EmptyState>
        </div>
      {/if}
      {#each shown as s, at (s.id)}
        <SidebarSection name={s.id} title={s.title} count={s.count} open={s.open} index={at} total={shown.length} action={s.id === 'requests' ? { label: 'New collection', run: () => (ui.newCollection = true) } : s.id === 'notebooks' ? { label: 'New notebook', run: () => (ui.newNotebook = { scope: app.activeCollection || '' }) } : undefined}>
          {#if s.id === 'notebooks'}<NotebooksList query={filterQuery} />{/if}
          {#each rowsOf(s) as node, i (node.id)}
            <TreeItem {node} depth={0} section={s.id} flat={listed} pos={i + 1} size={rowsOf(s).length} tint={!listed && app.rainbow.length ? app.rainbow[i % app.rainbow.length] : ''} query={filterQuery} />
          {/each}
          {#if s.id !== 'notebooks' && !s.roots.length && !searching}<p class="empty">{s.id === 'environments' ? 'No environments yet.' : s.id === 'flows' ? 'No flows yet.' : 'No requests yet.'}{#if s.id !== 'environments'}{' '}<Button variant="link" small onclick={() => (s.id === 'flows' ? WorkspaceService.NewScratchFlow() : WorkspaceService.NewScratchRequest()).catch(fail)}>{s.id === 'flows' ? 'New flow' : 'New request'}</Button>{/if}</p>{/if}
        </SidebarSection>
      {/each}
    {/if}
    {#if noMatches}<div class="scroll"><EmptyState kind="filtered" compact query={filterQuery.trim()} onclear={() => (query = '')} /></div>{/if}
  </div>
  {#if tools && !recentTab}
    <div class="toolsbox">
      <SidebarSection name={tools.id} title={tools.title} count={tools.count} open={tools.open}><ToolsList /></SidebarSection>
    </div>
  {/if}
  <HoverCard />
  {#if note && !peek}
    <!-- Before: the sidebar folded for a flow and stayed folded, and nothing said why. -->
    <p class="backnote" role="status">{note} <Button variant="link" small onclick={onkeepopen}>Always keep it open</Button> <IconButton icon="close" size="xs" label="Dismiss this note" onclick={onhidenote} /></p>
  {/if}
  {#if app.marked.length > 1}
    <div class="selbar" role="toolbar" aria-label="Marked rows">
      <span>{app.marked.length} selected</span>
      <span class="grow"></span>
      {#if onlyRequests}
        <button onclick={() => (ui.moving = [...app.marked])}>Move to…</button>
      {/if}
      {#if taggable}<Button small onclick={() => (ui.labellingMany = [...app.marked])}>Tags and status…</Button>{/if}
      {#each setItems as it (it.label)}<Button small onclick={it.run}>{it.label}</Button>{/each}
      <button title="Clear the selection (Esc)" onclick={() => (app.marked = [])}>Clear</button>
    </div>
  {/if}
  </div>
</aside>

<style>
  /* The head (menu, workspace, fold) stays on the frame, level with the tab strip beside it; the rest is a card under it. */
  aside {
    flex: none;
    display: flex;
    flex-direction: column;
    min-height: 0;
    margin: 0 var(--sp-1) 0 var(--sp-2);
  }
  /* Floating from the rail it is a card over the work, level with the work card, and the card casts the shadow. */
  aside.peeking { margin-left: var(--sp-1); }
  .backnote { flex: none; margin: 0; padding: var(--sp-1-5) var(--sp-3); border-top: 1px solid var(--line); color: var(--muted); font-size: var(--fs-sm); }
  aside.peeking .sidecard { box-shadow: var(--shadow); background: var(--panel); }
  .sidecard {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: color-mix(in srgb, var(--panel) 80%, var(--chrome));
    border: 1px solid var(--line);
    border-radius: var(--r-xl);
    box-shadow: var(--card-shadow);
    margin-bottom: var(--sp-2);
  }
  .head { position: relative; height: 44px; display: flex; align-items: center; gap: var(--sp-2); padding: 0 var(--sp-3); --wails-draggable: drag; }
  .head.mac { padding-left: calc(var(--sp-8) * 2 + var(--sp-5)); }
  .ws {
    --wails-draggable: no-drag; min-width: 0; display: flex; align-items: center; gap: var(--sp-1); padding: var(--sp-1) var(--sp-1-5); margin-left: calc(var(--sp-1-5) * -1);
    background: none; border: 0; border-radius: var(--r-md); color: var(--text); font: inherit; font-weight: var(--fw-strong);
  }
  .ws:hover, .ws[aria-expanded='true'] { background: var(--tint-hover); }
  .wsrow { padding: var(--sp-1-5) var(--sp-2) 0; }
  .wsrow .ws { width: 100%; margin-left: 0; }
  .wsname { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .caret { display: inline-flex; color: var(--muted); }
  .jump { margin: var(--sp-1-5) var(--sp-2); display: flex; align-items: center; gap: var(--sp-0-5); }
  .flip { display: inline-flex; transform: scaleX(-1); }
  .shead { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); padding: var(--sp-2) var(--sp-2) 0; }
  .views { display: inline-flex; gap: 1px; margin-left: auto; }
  .views > span { display: inline-flex; border-radius: var(--r-md); }
  .views > span.on { background: var(--tint-sel); }
  .views > span.on :global(.iconbtn) { color: var(--text); }
  /* A dot on the filter button while some filter is on, so a narrowed list is not mistaken for the whole. */
  .filterbtn { position: relative; display: inline-flex; }
  .filterbtn.on :global(.iconbtn) { color: var(--accent); }
  .filterbtn.on::after { content: ''; position: absolute; top: 3px; right: 3px; width: 6px; height: 6px; border-radius: 50%; background: var(--accent); pointer-events: none; }
  .recenthead { display: flex; align-items: center; justify-content: space-between; height: var(--row-h-lg); padding: 0 var(--sp-2); color: var(--muted); font-size: var(--fs-xs); font-weight: var(--fw-bold); letter-spacing: var(--ls-caps); text-transform: uppercase; }
  .recenthead :global(.link) { text-transform: none; letter-spacing: 0; font-weight: var(--fw-strong); font-size: var(--fs-sm); }
  .firstrun { margin: var(--sp-2); }
  .empty { margin: var(--sp-0-5) var(--sp-2) var(--sp-1-5) calc(var(--sp-6) + var(--sp-0-5)); color: var(--muted); font-size: var(--fs-sm); }
  .jump > :global(:first-child) { flex: 1; min-width: 0; }
  /* The gear, at the right of the head beside the workspace. */
  .cog { --wails-draggable: no-drag; flex: none; margin-left: auto; display: inline-flex; }
  .cog.on :global(.iconbtn) { color: var(--accent); background: var(--tint-sel); }
  /* The sections are one scrolling list with pinned headings (SidebarSection); so is the Recent tab. */
  .tree { flex: 1; min-height: 0; overflow: auto; }
  .toolsbox { flex: 0 1 auto; min-height: calc(var(--row-h-lg) + 1px); max-height: 40%; overflow: auto; border-top: 1px solid var(--line); }
  /* The card is round and the pinned headings are square: the last one would square off the card's foot, so the list (or the bar of marked rows under it) takes the card's curve. */
  .tree.last { border-radius: 0 0 calc(var(--r-xl) - 1px) calc(var(--r-xl) - 1px); }
  .scroll { flex: 1; min-height: 0; overflow: auto; padding: var(--sp-1) var(--sp-1-5) var(--sp-3); }
  .selbar {
    display: flex; align-items: center; gap: var(--sp-1-5); padding: var(--sp-1-5) var(--sp-2-5); border-top: 1px solid var(--line);
    font-size: var(--fs-sm); background: color-mix(in srgb, var(--accent) 8%, var(--panel)); border-radius: 0 0 calc(var(--r-xl) - 1px) calc(var(--r-xl) - 1px);
  }
  .selbar .grow { flex: 1; }
  .selbar button { background: none; border: 1px solid var(--line); border-radius: var(--r-md); color: var(--text); font: inherit; padding: var(--sp-0-5) var(--sp-2-5); }
  .selbar button:hover { background: var(--raised-3); }
</style>
