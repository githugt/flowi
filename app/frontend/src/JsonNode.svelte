<script lang="ts">
  import JsonNode from './JsonNode.svelte'
  import Icon from './Icon.svelte'
  import { childPath } from './lib/jsonpath'
  import Button from './Button.svelte'
  import { plural } from './lib/plural'
  import { copy } from './lib/clip'
  import { valueName, valueText } from './lib/jsonmenu'
  import { ui } from './lib/ui.svelte'

  let {
    value,
    name,
    path,
    selected,
    query,
    onpick,
    depth = 0,
    all = null,
    visible = null,
    folds = {},
    onfold,
  }: {
    value: unknown
    name: string
    path: string
    selected: string
    query: string
    onpick: (path: string) => void
    depth?: number
    all?: boolean | null
    /** The paths a search keeps (jsonvalue.visiblePaths), worked out once for the whole tree; null shows everything. */
    visible?: Set<string> | null
    /** The branches the person opened or shut by hand, by path: what a branch starts as when the tree is drawn again. */
    folds?: Record<string, boolean>
    onfold?: (path: string, open: boolean) => void
  } = $props()

  // A container shows its first PAGE members and offers the rest, so a body of ten thousand rows is not ten thousand
  // elements at once. A member that is picked (a search hit, a path) is always inside what is shown.
  // Before: every child of every open node was mounted.
  const PAGE = 100
  let limit = $state(PAGE)

  const container = $derived(value !== null && typeof value === 'object')
  const entries = $derived(container ? Object.entries(value as object) : [])
  const memberPath = (k: string) => childPath(path, Array.isArray(value) ? Number(k) : k)
  // What the search keeps of the members (all of them without a search).
  const kept = $derived(visible ? entries.filter(([k]) => visible.has(memberPath(k))) : entries)
  $effect(() => {
    if (!selected || !container) return
    const at = kept.findIndex(([k]) => {
      const p = memberPath(k)
      return selected === p || selected.startsWith(p + '.') || selected.startsWith(p + '[')
    })
    if (at >= limit) limit = (Math.floor(at / PAGE) + 1) * PAGE
  })
  const isArray = $derived(Array.isArray(value))
  // svelte-ignore state_referenced_locally
  let open = $state(folds[path] ?? all ?? depth < 2) // only the first two levels start open, unless Expand all or Collapse all was used or the person left it otherwise
  // A search opens what matches.
  const shown = $derived(query ? true : open)
  const preview = $derived(container ? (isArray ? `[${plural(entries.length, 'item')}]` : `{${plural(entries.length, 'key')}}`) : JSON.stringify(value))
  const kind = $derived(value === null ? 'null' : typeof value)
  // Right-click copies what the row holds or where it is.
  function menu(e: MouseEvent) {
    e.preventDefault()
    ui.openMenu(e.clientX, e.clientY, [
      { label: 'Copy value', run: () => void copy(valueText(value), valueName(path)) },
      { label: 'Copy path', run: () => void copy(path, 'the path') },
    ])
  }
</script>

{#if !visible || visible.has(path)}
  <div class="node" role="none">
    <!-- A tree row: the arrow keys move between the rows (ResponsePane handles them), Right opens and Left shuts. Only
         the picked row, or the first before anything is picked, is a tab stop. -->
    <div class="row" class:sel={selected === path} role="treeitem" aria-level={depth + 1} aria-selected={selected === path} aria-expanded={container ? shown : undefined}
      tabindex={selected === path || (!selected && depth === 0) ? 0 : -1} data-path={path} data-depth={depth} style:padding-left={`${depth * 14}px`}
      onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onpick(path) } }}>
      <button class="twist" tabindex="-1" onclick={() => { open = !open; onfold?.(path, open) }} disabled={!container} aria-label={open ? 'Collapse' : 'Expand'}>{#if container}<Icon name={shown ? 'chevd' : 'chevr'} size={12} />{/if}</button>
      <button class="label" tabindex="-1" onclick={() => onpick(path)} oncontextmenu={menu}>
        <span class="key">{name}</span><span class="colon">:</span>
        <span class="val {kind}">{preview}</span>
      </button>
    </div>
    {#if container && shown}
      <div role="group">
        {#each kept.slice(0, limit) as [k, v] (k)}
          <JsonNode value={v} name={k} path={memberPath(k)} {selected} {query} {onpick} {all} {visible} {folds} {onfold} depth={depth + 1} />
        {/each}
        {#if kept.length > limit}
          <div class="more" style:padding-left={`${(depth + 1) * 14 + 16}px`}>
            <Button small variant="link" onclick={() => (limit += PAGE)}>Show {Math.min(PAGE, kept.length - limit)} more of {kept.length - limit}</Button>
            <Button small variant="link" onclick={() => (limit = kept.length)}>Show all</Button>
          </div>
        {/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .more { display: flex; gap: 12px; padding-top: 2px; }
  .row:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .row { display: flex; align-items: baseline; gap: 2px; border-radius: var(--r-sm); }
  .row.sel { background: var(--tint-sel); }
  button { background: none; border: 0; color: inherit; font: inherit; padding: 0; text-align: left; }
  .twist { display: inline-flex; align-items: center; justify-content: center; width: 14px; color: var(--muted); }
  .label { display: flex; gap: 6px; flex: 1; min-width: 0; }
  .key { color: var(--accent); }
  .colon { color: var(--muted); }
  .val { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .val.string { color: var(--ok); }
  .val.number { color: var(--warn); }
  .val.boolean, .val.null { color: var(--literal); }
  .val.object { color: var(--muted); }
</style>
