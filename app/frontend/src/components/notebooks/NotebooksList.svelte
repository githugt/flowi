<script lang="ts">
  // The sidebar's Notebooks section, drawn as the Flows section is: each collection is a row that folds, its notebooks sit
  // under it in the folders they are kept in, and a row opens the notebook as a tab. A search narrows by name and keeps the
  // folders that lead to a match open.
  // Before: the rows were a flat list with the collection named above only when there was more than one.
  import { onMount } from 'svelte'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { notebooks } from '$lib/notebooks/notebooks.svelte'
  import { notebookNode, notebookTree, alreadyIn, type NotebookRow } from '$lib/notebooks/notebooks'
  import { deleteNotebook, duplicateNotebook, moveNotebookInto, renameNotebook } from '$lib/notebooks/actions'
  import { anchorAt } from '$lib/menu/menuanchor'
  import { notebookDrafts } from '$lib/notebooks/drafts.svelte'
  import { treeState } from '$lib/tree/treestate.svelte'
  import Icon from '../display/Icon.svelte'
  import Button from '../ui/Button.svelte'

  let { query = '' }: { query?: string } = $props()

  // Each level indents by this much, as the tree's rows do.
  const INDENT = 14

  onMount(() => notebooks.start())
  const q = $derived(query.trim().toLowerCase())
  const groups = $derived(
    notebooks.view.scopes
      .map((s) => ({ ...s, rows: notebookTree(s.notebooks, query) }))
      .filter((s) => s.rows.length),
  )
  const keyOf = (scope: string, id = '') => `notebooks|${scope}${id ? `|${id}` : ''}`
  const shown = (key: string) => treeState.isOpen(key) || !!q

  // A right-click (or the Menu key, or Shift+F10) on a notebook opens what can be done to it; F2 renames it and Delete deletes it.
  // Before: the rows had no menu at all, so a notebook could not be renamed, moved, copied or deleted.
  function notebookMenu(scope: string, name: string, node: string, x: number, y: number) {
    ui.openMenu(x, y, [
      { label: 'Open', run: () => app.openScreen(node, name) },
      { label: 'Rename or move…', run: () => renameNotebook(scope, name) },
      { label: 'Duplicate', run: () => void duplicateNotebook(scope, name) },
      { label: '', separator: true, run: () => {} },
      { label: 'Delete…', run: () => deleteNotebook(scope, name) },
    ])
  }
  function collectionMenu(scope: string, x: number, y: number) {
    ui.openMenu(x, y, [{ label: 'New notebook…', run: () => (ui.newNotebook = { scope }) }])
  }
  function contextOf(e: MouseEvent, open: (x: number, y: number) => void) {
    e.preventDefault()
    // The Menu key sends this event with no pointer position: open beside the row instead.
    if (e.clientX === 0 && e.clientY === 0) {
      const at = anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { gap: 0 })
      return open(at.x, at.y)
    }
    open(e.clientX, e.clientY)
  }
  function keysOf(e: KeyboardEvent, scope: string, name: string, node: string) {
    if (e.key === 'F2') { e.preventDefault(); renameNotebook(scope, name) }
    else if (e.key === 'Delete') { e.preventDefault(); deleteNotebook(scope, name) }
    else if (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) {
      e.preventDefault()
      const at = anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { gap: 0 })
      notebookMenu(scope, name, node, at.x, at.y)
    }
  }

  // A notebook is dragged onto a folder (or onto its collection, for the top) to move it there. A press only becomes a drag
  // after a few pixels, and the click that ends a drag is not a click.
  // Before: a notebook stayed in the folder it was made in.
  let drag = $state<{ scope: string; name: string; startY: number; active: boolean; over: string } | null>(null)
  let justDragged = false
  function down(e: PointerEvent, scope: string, name: string) {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey) return
    drag = { scope, name, startY: e.clientY, active: false, over: '' }
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  }
  const dropAt = (e: PointerEvent) => document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>('[data-notebook-drop]') ?? null
  function move(e: PointerEvent) {
    if (!drag || (!drag.active && Math.abs(e.clientY - drag.startY) < 5)) return
    drag.active = true
    const row = dropAt(e)
    const [scope, folder = ''] = (row?.dataset.notebookDrop ?? '').split('|')
    drag.over = row && scope === drag.scope && !alreadyIn(drag.name, folder) ? row.dataset.notebookDrop! : ''
  }
  function up(e: PointerEvent) {
    const d = drag
    drag = null
    if (!d?.active) return
    justDragged = true
    setTimeout(() => (justDragged = false))
    const row = dropAt(e)
    const [scope, folder = ''] = (row?.dataset.notebookDrop ?? '').split('|')
    if (row && scope === d.scope) void moveNotebookInto(d.scope, d.name, folder)
  }
  const open = (node: string, name: string) => !justDragged && app.openScreen(node, name)
</script>

{#snippet rowsOf(scope: string, rows: NotebookRow[], depth: number)}
  {#each rows as r, i (r.id)}
    {#if r.folder}
      {@const key = keyOf(scope, r.id)}
      <button class="row" role="treeitem" aria-level={depth + 1} aria-expanded={shown(key)} aria-selected="false" aria-setsize={rows.length} aria-posinset={i + 1} class:drop={drag?.over === `${scope}|${r.id}`} data-notebook-drop={`${scope}|${r.id}`} data-tree-stop data-tree-row={key} style:margin-left={`${depth * INDENT}px`} style:width={`calc(100% - ${depth * INDENT}px)`} onclick={() => treeState.toggle(key)}>
        <span class="twist" class:open={shown(key)} aria-hidden="true"><Icon name="chevr" size="xs" /></span>
        <span class="folder" aria-hidden="true"><Icon name="folder" size="sm" /></span>
        <span class="label">{r.label}</span>
      </button>
      {#if shown(key)}
        <div class="kids" role="group" style:--guide={`${8 + depth * INDENT + 6}px`}>{@render rowsOf(scope, r.children, depth + 1)}</div>
      {/if}
    {:else}
      {@const node = notebookNode(scope, r.id)}
      <button class="row" class:active={app.active === node} class:dragging={drag?.active && drag.name === r.id && drag.scope === scope} role="treeitem" aria-level={depth + 1} aria-selected={app.active === node} aria-setsize={rows.length} aria-posinset={i + 1} aria-current={app.active === node ? 'page' : undefined} data-tree-stop data-tree-row={node} style:margin-left={`${depth * INDENT}px`} style:width={`calc(100% - ${depth * INDENT}px)`} title={r.problems ? `${r.problems} of its blocks cannot run` : r.id} onclick={() => open(node, r.id)} oncontextmenu={(e) => contextOf(e, (x, y) => notebookMenu(scope, r.id, node, x, y))} onkeydown={(e) => keysOf(e, scope, r.id, node)} onpointerdown={(e) => down(e, scope, r.id)} onpointermove={move} onpointerup={up} onpointercancel={() => (drag = null)}>
        <span class="folder" aria-hidden="true"><Icon name="docs" size="sm" /></span>
        <span class="label">{r.label}</span>
        {#if notebookDrafts.isDirty(node)}<span class="dirtydot" title="Unsaved changes" role="img" aria-label="Unsaved changes"></span>{/if}
        {#if r.problems}<span class="flag" role="img" aria-label={`${r.problems} blocks cannot run`}><Icon name="alert" size="xs" /></span>{/if}
        <span class="blocks muted">{r.blocks}</span>
      </button>
    {/if}
  {/each}
{/snippet}

<div role="tree" aria-label="Notebooks">
  {#each groups as g (g.scope)}
    {@const key = keyOf(g.scope)}
    <button class="row coll" class:drop={drag?.over === `${g.scope}|`} data-notebook-drop={`${g.scope}|`} role="treeitem" aria-level="1" aria-selected="false" aria-expanded={shown(key)} data-tree-stop data-tree-row={key} onclick={() => treeState.toggle(key)} oncontextmenu={(e) => contextOf(e, (x, y) => collectionMenu(g.scope, x, y))}>
      <span class="twist" class:open={shown(key)} aria-hidden="true"><Icon name="chevr" size="xs" /></span>
      <span class="folder" aria-hidden="true"><Icon name="folder" size="sm" /></span>
      <span class="label">{g.label}</span>
    </button>
    {#if shown(key)}
      <div class="kids" role="group" style:--guide={`${8 + 6}px`}>{@render rowsOf(g.scope, g.rows, 1)}</div>
    {/if}
  {/each}
</div>
{#if !groups.length && !q}
  <p class="empty">No notebooks yet. <Button variant="link" small onclick={() => (ui.newNotebook = { scope: app.activeCollection || '' })}>New notebook</Button></p>
{/if}

<style>
  .row { display: flex; align-items: center; gap: var(--sp-2); width: 100%; height: var(--row-h); padding: 0 var(--sp-2); background: none; border: 0; border-radius: var(--r-lg); color: var(--text); font: inherit; font-size: calc(var(--fs-md) - 0.5px); text-align: left; cursor: default; }
  .row:hover { background: var(--tint-hover); }
  .row.active { background: var(--tint-sel); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 30%, transparent); }
  .row:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; box-shadow: inset 3px 0 0 var(--accent); }
  .row.drop { background: var(--tint-sel); box-shadow: inset 0 0 0 1px var(--accent); }
  .row.dragging { opacity: 0.5; }
  .coll { font-weight: var(--fw-strong); }
  .twist { flex: none; width: 12px; height: 12px; color: var(--muted); display: grid; place-items: center; transition: transform var(--t-base) var(--ease-out); }
  .twist.open { transform: rotate(90deg); }
  .folder { flex: none; display: inline-flex; color: var(--muted); }
  .coll .folder { color: var(--text); }
  .label { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .kids { position: relative; }
  .kids::before { content: ''; position: absolute; top: 0; bottom: 0; left: var(--guide); width: 1px; background: var(--line); pointer-events: none; }
  .flag { color: var(--warn); display: inline-flex; }
  .dirtydot { flex: none; width: 7px; height: 7px; border-radius: 50%; background: var(--accent); }
  .blocks { font-size: var(--fs-sm); }
  .muted { color: var(--muted); }
  .empty { margin: var(--sp-0-5) var(--sp-2) var(--sp-1-5) calc(var(--sp-6) + var(--sp-0-5)); color: var(--muted); font-size: var(--fs-sm); }
</style>
