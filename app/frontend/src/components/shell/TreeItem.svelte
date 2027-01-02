<script lang="ts">
  import Mark from '../display/Mark.svelte'
  import { rowTitle } from '$lib/tree/rowtitle'
  import { clamp } from '$lib/format/clamp'
  import { menuItemForKey } from '$lib/keys/typeahead'
  import { moveAnnouncement } from '$lib/app/announce'
  import { markableRows, rangeBetween, stepTarget, treeKeyAction } from '$lib/tree/treekeys'
  import { tick } from 'svelte'
  import { app } from '$lib/app/app.svelte'
  import type { TreeNode } from '$lib/app/types'
  import TreeItem from './TreeItem.svelte'
  import { rowMenu } from '$lib/menu/menus'
  import { ui } from '$lib/app/ui.svelte'
  import Verb from '../display/Verb.svelte'
  import Icon from '../display/Icon.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import StatusIcon from '../display/StatusIcon.svelte'
  import { hover } from '$lib/tree/hovercard.svelte'
  import { menuRowOf, subtitle, type RowNode, type SectionId } from '$lib/tree/sidebarview'
  import { highlightParts } from '$lib/tree/treefilter'
  import { WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { moved } from '$lib/ui/reorder'
  import { moveRequests, movingWith } from '$lib/tree/move'
  import { treeState } from '$lib/tree/treestate.svelte'
  import { changed, fold } from '$lib/ui/motion'
  import { flowResult, requestResult } from '$lib/tree/rowmark'

  // query: the "Jump to…" text; while there is one, groups show open so every hit is visible, and rows keep their order.
  // section: the part of the sidebar the row is in; a collection is in two (Requests and Flows), so its fold is kept
  // for each. flat: the list view, a row with its place under its name, and no folding.
  let { node, depth, parent, tint = '', query = '', section = '', flat = false, pos = 0, size = 0 }: { node: RowNode; depth: number; parent?: RowNode; tint?: string; query?: string; section?: SectionId | ''; flat?: boolean; /** Its place among the rows beside it, and how many there are (1-based): what a screen reader says as "3 of 9". */ pos?: number; size?: number } = $props()
  // Each level indents by this much (the mockup's 14); the guide line under a group sits at the middle of its chevron.
  // A request has no chevron, so its chip starts at the row's own padding, level with the chevron of a folder beside it.
  // Before: it kept an empty slot where the chevron would be, which put the chip 20px in from the highlight's left edge.
  const INDENT = 14
  const foldKey = $derived(node.kind === 'collection' && section ? `${section}|${node.id}` : node.id)
  const open = $derived(treeState.isOpen(foldKey))
  const shown = $derived(open || !!query)
  // A group the person just opened: its rows unroll (see .kids). Not for a very long group, whose rows would be laid out on every frame.
  const ANIMATED_KIDS = 60
  // The first rows of a group opened by hand arrive one after another, --t-stagger (25 ms) apart; the rest come with the fifth, so the last
  // one has finished when the group's own opening does (the group's animation ends the whole thing).
  const STAGGERED = 5
  let opening = $state(false)
  // A group the person just closed by hand rolls up (the same limit, and the same two ways it is not done: a search ending, a tree being rebuilt).
  let closing = $state(false)
  const branch = $derived(!flat && !['request', 'environment', 'flow', 'missing', 'broken'].includes(node.kind))
  // A collection or a folder has the folder icon; a request or a flow has its pill instead, so the two are told apart.
  const isFolder = $derived(node.kind === 'folder')
  const starred = $derived(node.kind === 'collection' && app.sidebar.favourites.includes(node.id))
  const starrable = $derived(node.kind === 'collection' && !node.scratch)
  const active = $derived(app.active === node.id)
  // An open request says its verb itself. Before: a pasted POST stayed "GET" here until it was saved.
  const verb = $derived(app.requests[node.id]?.verb || node.method)

  const markable = $derived(['request', 'flow', 'environment'].includes(node.kind))
  // How the last run or send went, for the items that are open (the others have not run in this window).
  const result = $derived(node.kind === 'flow' ? flowResult(app.flows[node.id]?.run) : node.kind === 'request' ? requestResult(app.requests[node.id]?.response) : '')
  const marked = $derived(app.marked.includes(node.id))

  // Requests, flows and environments are marked for actions on several at once. Cmd/Ctrl-click marks or
  // unmarks a row, and Shift-click marks the rows from the last one clicked. The first Cmd-click used to
  // mark only itself, leaving out the row that was open, so two clicks seemed to select one row.

  function rangeTo(id: string): string[] {
    return rangeBetween(markableRows(), app.markAnchor || app.active, id)
  }

  function click(e: MouseEvent) {
    hover.leave()
    if (justDragged) {
      justDragged = false
      return
    }
    if (e.shiftKey && markable) {
      app.marked = rangeTo(node.id)
      return
    }
    if ((e.metaKey || e.ctrlKey) && markable) {
      const withOpen = !app.marked.length && app.active && app.active !== node.id && markableRows().includes(app.active)
      app.marked = marked ? app.marked.filter((m) => m !== node.id) : withOpen ? [app.active, node.id] : [...app.marked, node.id]
      app.markAnchor = node.id
      return
    }
    app.marked = []
    app.markAnchor = node.id
    // Open in editor, keep mine or theirs, install the merge driver: the dialog offers them. Flowi reads the file again when it changes.
    if (node.kind === 'broken') return void (ui.conflict = node.id)
    if (branch) {
      // Opening by hand unrolls the group; opening because a search matched, or when the tree is built, does not.
      opening = !shown && (node.children?.length ?? 0) <= ANIMATED_KIDS
      closing = open && !query && (node.children?.length ?? 0) <= ANIMATED_KIDS
      treeState.toggle(foldKey)
      // The group leaves in the update this click causes, and reads `closing` as it starts; after that it is spent.
      if (closing) void tick().then(() => (closing = false))
    } else app.open(node)
  }

  // Dragging a row among its siblings changes the order they are shown in, kept in the folder's _folder.yaml.
  // Dragging requests onto a collection or a request folder, in any collection, moves them there (with the
  // other marked rows when the dragged one is marked): before, a drag could only reorder.
  // A press only becomes a drag after a few pixels; the click that ends a drag is not a click.
  // A filtered parent lists only some of its children, so the order it would save would be wrong.
  const reorderable = $derived(!query && !flat && !!parent && !!node.name && ['request', 'flow', 'folder'].includes(node.kind) && ['requests', 'flows', 'folder', 'collection'].includes(parent.kind))
  const movable = $derived(node.kind === 'request' || node.kind === 'flow')
  // Rows requests can be dropped into ('requests'), and the rows flows can be dropped into ('flows': a folder of the flows, or
  // the collection in the Flows section; a flow stays in its collection). Before: a flow could not be moved.
  const dropKind = $derived(flat ? '' : node.kind === 'collection' ? (section === 'flows' ? 'flows' : 'requests') : node.kind === 'folder' ? (node.tree ?? '') : '')
  const wants = $derived(node.kind === 'flow' ? 'flows' : 'requests')
  let drag = $state<{ startY: number; active: boolean; over: string; after: boolean; into: string } | null>(null)
  let justDragged = false

  function down(e: PointerEvent) {
    if (!(reorderable || movable) || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return
    drag = { startY: e.clientY, active: false, over: '', after: false, into: '' }
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  }

  function move(e: PointerEvent) {
    if (!drag) return
    if (!drag.active && Math.abs(e.clientY - drag.startY) < 5) return
    drag.active = true
    hover.leave()
    drag.over = drag.into = ''
    app.treeDrop = null
    const row = document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>('[data-tree-row]')
    if (!row || row.dataset.treeRow === node.id) return
    const sibling = reorderable && parent ? (parent.children ?? []).find((c) => c.id === row.dataset.treeRow) : undefined
    if (sibling) {
      const r = row.getBoundingClientRect()
      drag.over = sibling.id
      drag.after = e.clientY > r.top + r.height / 2
      app.treeDrop = { id: sibling.id, after: drag.after }
    } else if (movable && row.dataset.drop === wants) {
      drag.into = row.dataset.treeRow!
      app.treeDrop = { id: drag.into, after: false, into: true }
    }
  }

  function up() {
    const d = drag
    drag = null
    app.treeDrop = null
    if (!d?.active) return
    justDragged = true
    if (d.into) return void moveRequests(movingWith(node.id), d.into)
    if (!d.over || !parent) return
    const names = siblingNames()
    const from = names.indexOf(node.name!)
    const target = names.indexOf((parent.children ?? []).find((c) => c.id === d.over)?.name ?? '')
    if (from < 0 || target < 0) return
    // Dropped after the row under it: its place, unless the dragged row was above it (the list shifts up).
    reorderTo(names, from, d.after ? (from < target ? target : target + 1) : from < target ? target - 1 : target)
  }

  const siblingNames = () => (parent?.children ?? []).map((c) => c.name ?? '').filter(Boolean)
  function reorderTo(names: string[], from: number, to: number) {
    if (!parent) return
    const next = moved(names, from, clamp(to, 0, names.length - 1))
    // A collection in a section stands for the group of its children (Requests or Flows): that is what is reordered.
    if (next.join('/') !== names.join('/')) WorkspaceService.Reorder(parent.groupId ?? parent.id, next, false)
  }

  let row = $state<HTMLButtonElement>()
  // Alt+Up and Alt+Down move the row one place among its siblings, as a drag does; the focus stays on it.
  async function moveBy(up: boolean) {
    const names = siblingNames()
    const from = names.indexOf(node.name ?? '')
    const to = stepTarget(from, names.length, up)
    if (!reorderable || to < 0) return
    reorderTo(names, from, to)
    // The row is redrawn in its new place, and a screen reader is not told where that is.
    // Before: Alt+Up and Alt+Down said nothing.
    ui.said = moveAnnouncement(node.name ?? '', to + 1, names.length)
    await tick()
    row?.focus()
  }

  // A row's menu from the keyboard opens beside the row, not at the corner of the window.
  async function openMenuAtRow() {
    if (node.kind === 'broken' || !row) return
    const r = row.getBoundingClientRect()
    ui.openMenu(r.left + Math.min(r.width / 2, 120), r.bottom, await rowMenu(node.id, menuRowOf(node)))
  }

  // F2 renames and Delete deletes the row in focus, through the same menu entries (and questions) as the right-click.
  // Space marks the row (Enter opens it), Shift+Arrow marks the rows it passes, Alt+Arrow moves it, and the Menu key or
  // Shift+F10 opens its menu. The tree moves the focus itself (Sidebar); the mark follows it here.
  async function keys(e: KeyboardEvent) {
    const action = treeKeyAction(e)
    if (action === 'menu') {
      e.preventDefault()
      return void openMenuAtRow()
    }
    if (action === 'move-up' || action === 'move-down') {
      e.preventDefault()
      return void moveBy(action === 'move-up')
    }
    if (action === 'mark' && markable) {
      e.preventDefault()
      app.markAnchor = app.markAnchor || node.id
      app.marked = marked ? app.marked.filter((m) => m !== node.id) : [...app.marked, node.id]
      return
    }
    if (node.kind === 'broken') return
    if (e.key !== 'F2' && e.key !== 'Delete') return
    e.preventDefault()
    menuItemForKey(await rowMenu(node.id, menuRowOf(node)), e.key)?.run()
  }
  // Space clicks a button when it is let go; a marking Space must not also open the row.
  function keyup(e: KeyboardEvent) {
    if (markable && treeKeyAction(e) === 'mark') e.preventDefault()
    if (e.key === 'ContextMenu') e.preventDefault()
  }

  async function contextmenu(e: MouseEvent) {
    e.preventDefault()
    if (node.kind === 'broken') return
    // The Menu key sends this event with no pointer position (the window's corner): open beside the row instead.
    if (e.clientX === 0 && e.clientY === 0) return void openMenuAtRow()
    ui.openMenu(e.clientX, e.clientY, await rowMenu(node.id, menuRowOf(node)))
  }
</script>

<div class="item" role="none" class:leaf={!branch} class:flat style:--i={pos ? Math.min(pos - 1, STAGGERED - 1) : undefined}>
  <!-- The row is the tree item, so a screen reader hears its name, level, place and state, not "button".
       Marked rows are aria-selected; the open one is the current item. One row in the tree is a tab stop (Sidebar). -->
  <button bind:this={row} use:changed={result} class="row" role="treeitem" aria-level={depth + 1} aria-setsize={size || undefined} aria-posinset={pos || undefined} aria-selected={marked} aria-current={active ? 'true' : undefined} aria-expanded={branch ? shown : undefined} data-tree-stop tabindex="-1" class:active class:marked class:broken={node.kind === 'broken'} class:coll={node.kind === 'collection'} class:flat class:dragging={drag?.active}
    class:dropBefore={app.treeDrop?.id === node.id && !app.treeDrop.into && !app.treeDrop.after}
    class:dropAfter={app.treeDrop?.id === node.id && !app.treeDrop.into && app.treeDrop.after}
    class:dropInto={!!dropKind && app.treeDrop?.id === node.id && app.treeDrop.into}
    data-tree-row={node.id} style:--tint={tint || undefined} data-markable={markable ? '' : undefined} data-drop={dropKind || undefined} style:margin-left={flat || !depth ? undefined : `${depth * INDENT}px`} style:width={flat || !depth ? undefined : `calc(100% - ${depth * INDENT}px)`}
    onclick={click} onkeydown={keys} onkeyup={keyup} oncontextmenu={contextmenu} onpointerdown={(e) => { hover.leave(); down(e) }} onpointermove={move} onpointerup={up} onpointercancel={up}
    onpointerenter={(e) => hover.enter(e.currentTarget, node.id)} onpointerleave={() => hover.leaveSoon()} onfocus={(e) => hover.enter(e.currentTarget, node.id)} onblur={() => hover.leave()}>
    {#if !flat && branch}<span class="twist" class:open={shown} aria-hidden="true"><svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M9 6l6 6-6 6" /></svg></span>{/if}
    {#if isFolder}<span class="folder" aria-hidden="true"><Icon name="folder" size="sm" /></span>
    {:else if node.kind === 'collection' && node.scratch}<span class="folder" aria-hidden="true"><Icon name="note" size="sm" /></span>
    {:else if node.kind === 'environment'}<span class="folder" aria-hidden="true"><Icon name="globe" size="sm" /></span>
    {:else if node.kind === 'request' && verb}<span class="method"><Verb {verb} short compact /></span>{:else if node.kind === 'flow'}<span class="method"><Verb verb="FLOW" compact /></span>{:else if node.kind === 'broken'}<span class="method"><span class="unmerged" role="img" aria-label="Cannot load"><Icon name="alert" size="xs" /> unmerged</span></span>{/if}
    <span class="text"><span class="label">{#if query}{#each highlightParts(node.label, query) as part}{#if part.hit}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}{:else}{node.label}{/if}</span>{#if flat && subtitle(node)}<span class="sub">{subtitle(node)}</span>{/if}</span>
    {#if node.status}<StatusIcon mark={node.status} size="xs" />{/if}
    {#if markable && app.isDirty(node.id)}<span class="dirtydot" title="Unsaved changes" role="img" aria-label="Unsaved changes"></span>{/if}
    {#if node.kind === 'environment'}
      {#if app.tree?.selected === node.label}<span class="flag">Active</span>{/if}
      {#if app.envIssues[node.id]}<span class="issues">{app.envIssues[node.id]} unresolved</span>{/if}
    {/if}
    <!-- Only a run that failed is marked: a tick on every row that passed is the usual case and tells the eye nothing. -->
    {#if result === 'failed'}<span class="result pingmark {result}" title="The last run failed" role="img" aria-label="The last run failed"><Mark g="✗" /></span>{/if}
    {#if starrable}<span class="starslot" aria-hidden="true"></span>{/if}
  </button>
  {#if starrable}
    <span class="star" class:on={starred}><IconButton icon="star" size="sm" filled={starred} label={starred ? `Take ${node.label} off the favourites` : `Add ${node.label} to the favourites`} hint={starred ? 'Favourite: click to unpin' : 'Pin to the top'} aria-pressed={starred} onclick={() => WorkspaceService.ToggleFavourite(node.id)} /></span>
  {/if}
  {#if branch && shown}
    <div class="kids" class:opening out:fold={{ quiet: !closing }} role="group" style:--guide={`${8 + depth * INDENT + 6}px`} onanimationend={(e) => e.target === e.currentTarget && (opening = false)}>
      <div class="kidsin">
        {#each node.children ?? [] as child, i (child.id)}
          <TreeItem node={child} depth={depth + 1} parent={node} {query} {section} pos={i + 1} size={(node.children ?? []).length} />
        {/each}
      </div>
    </div>
  {/if}
</div>

<style>
  /* A row far off screen is not laid out or painted: a collection of thousands of requests stays quick to scroll. */
  .leaf { content-visibility: auto; contain-intrinsic-size: auto var(--row-h); }
  .item { position: relative; }
  .leaf.flat { contain-intrinsic-size: auto var(--row-h-lg); }
  /* While a group unrolls (.kids.opening below), its rows are laid out in a grid row growing from nothing. WebKitGTK, the
     desktop window's engine, then skips them for good: they keep their height, but nothing is painted until the app
     restarts. A group that unrolls is never long (ANIMATED_KIDS), so its rows are drawn in full while it opens and
     skipped again once it has opened.
     Before: a group opened by hand showed an empty gap where its requests were (until the app restarted). */
  .kids.opening :global(.leaf) { content-visibility: visible; }
  /* A collection row tinted by the custom palette's rainbow (the colour is the palette's; the text stays the theme's). */
  .row[style*="--tint"] { background: color-mix(in srgb, var(--tint) 22%, transparent); }
  .row {
    display: flex;
    align-items: center;
    gap: var(--sp-2);
    width: 100%;
    text-align: left;
    background: none;
    border: 0;
    border-radius: var(--r-lg);
    color: var(--text);
    font: inherit;
    font-size: calc(var(--fs-md) - 0.5px);
    height: var(--row-h);
    padding: 0 var(--sp-2);
    cursor: default;
  }
  .row.dragging { opacity: 0.5; }
  .row.dropBefore { box-shadow: inset 0 2px 0 var(--accent); }
  .row.dropAfter { box-shadow: inset 0 -2px 0 var(--accent); }
  .row.dropInto { box-shadow: inset 0 0 0 2px var(--accent); background: color-mix(in srgb, var(--accent) 16%, transparent); }
  .row:hover { background: var(--tint-hover); }
  /* A mark is a tint and a ring, so it does not rest on the colour alone. */
  .row.marked { background: color-mix(in srgb, var(--accent) 32%, transparent); box-shadow: inset 0 0 0 1px var(--accent); }
  /* The open row is a tint with a ring in the accent, as the mockup draws it. */
  .row.active { background: var(--tint-sel); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 30%, transparent); }
  /* The ring and the bar mark keyboard focus only; the open row is shown by its fill. */
  .row:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; box-shadow: inset 3px 0 0 var(--accent); }
  /* A collection reads a little stronger than the folders and requests under it. Only folders have the folder icon, so a
     folder is not taken for a collection; Drafts, the one special collection, has a note. */
  .coll { font-weight: var(--fw-strong); }
  .folder { flex: none; display: inline-flex; color: var(--muted); }
  .coll .folder { color: var(--text); }
  .text { min-width: 0; display: flex; flex-direction: column; }
  /* The list view: a row is two lines, the name and where it lives, so a hit among many says which collection and folder it is in. */
  .row.flat { height: auto; min-height: var(--row-h-lg); padding: var(--sp-1) var(--sp-2); }
  .sub { color: var(--muted); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* The star sits over the end of a collection's row: faint until the row is pointed at, then solid, and it stays when on. */
  .starslot { flex: none; width: 24px; }
  /* 16px from the list's edge, as the mockup's, so the scrollbar (10px, over the edge when it shows) does not reach it. Before: 10px. */
  .star { position: absolute; right: var(--sp-2); top: calc((var(--row-h) - 24px) / 2); opacity: 0; transition: opacity var(--t-fast) var(--ease-out); }
  .item:hover > .star, .star:focus-within, .star.on { opacity: 1; }
  .star.on { color: var(--warn); }
  .star.on :global(.iconbtn) { color: var(--warn); }
  .twist { flex: none; width: 12px; height: 12px; color: var(--muted); display: grid; place-items: center; transition: transform var(--t-base) var(--ease-out); }
  .twist.open { transform: rotate(90deg); }
  .row.broken .label { color: var(--fail-text); text-decoration: line-through; text-decoration-color: color-mix(in srgb, var(--fail) 50%, transparent); }
  .unmerged { color: var(--fail-text); font-size: var(--fs-sm); white-space: nowrap; }
  .label mark { background: none; color: var(--accent); font-weight: var(--fw-bold); }
  .dirtydot { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--accent); margin-left: var(--sp-1); }
  /* An environment row: a green "Active" flag for the one sends use, and what is unresolved in it, at the row's end. */
  /* Named flag, not active: the open row has the class active too, and this green pill was drawn on it (green, smaller type, a capsule). */
  .flag { flex: none; margin-left: auto; padding: 1px var(--sp-2); border-radius: var(--r-pill); font-size: var(--fs-xs); font-weight: var(--fw-strong); color: var(--ok); background: color-mix(in srgb, var(--ok) 16%, transparent); }
  .issues { flex: none; margin-left: auto; font-size: var(--fs-sm); color: var(--muted); }
  .flag + .issues { margin-left: var(--sp-1); }
  .result { flex: none; font-size: var(--fs-sm); margin-left: var(--sp-1); transition: color var(--t-base) var(--ease-out); }
  .result.failed { color: var(--fail-text); }
  .label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* Wide enough for the longest short verb (KAFKA, PATCH) so the names after the pills line up. */
  .method { flex: none; min-width: 36px; display: inline-flex; }
  /* A guide line down a group's children, shown while the pointer is over the tree. */
  .kids { position: relative; }
  .kids::before { content: ''; position: absolute; top: 0; bottom: 0; left: var(--guide); width: 1px; background: var(--line); opacity: 0; pointer-events: none; transition: opacity var(--t-base) var(--ease-out); }
  :global(.tree:hover) .kids::before { opacity: 0.4; }
  /* Opening a group by hand: the rows unroll from the top over the slow duration (the height grows through the grid row, so the
     rows below slide down and nothing jumps) and the children ease in one after another, --t-stagger (25 ms) apart, each from 4 px to the
     left. Closing is quicker (lib/ui/motion fold). Under reduced motion app.css makes this 0.01 ms and drops the delays.
     Before: 180 ms, and all the rows arrived together. */
  .kids.opening { display: grid; animation: kidsopen var(--t-slow) var(--ease-out); }
  .kids.opening > .kidsin { min-height: 0; overflow: hidden; }
  .kids.opening > .kidsin > :global(.item) { animation: kidin var(--t-base) var(--ease-out) both; animation-delay: calc(var(--i, 0) * var(--t-stagger)); }
  @keyframes kidsopen { from { grid-template-rows: 0fr; opacity: 0; } to { grid-template-rows: 1fr; opacity: 1; } }
  @keyframes kidin { from { opacity: 0; transform: translateX(-4px); } }
</style>
