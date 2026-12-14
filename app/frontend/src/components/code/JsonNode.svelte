<script lang="ts">
  import type { Snippet } from 'svelte'
  import JsonNode from './JsonNode.svelte'
  import Icon from '../display/Icon.svelte'
  import { childPath } from '$lib/response/jsonpath'
  import Button from '../ui/Button.svelte'
  import { plural } from '$lib/format/plural'
  import { copy } from '$lib/ui/clip'
  import { valueName, valueText } from '$lib/response/jsonmenu'
  import { ui } from '$lib/app/ui.svelte'
  import { foldText, lineCount, markSymbol, markWords, type DiffMarks, type FieldMark } from '$lib/response/diffmarks'
  import { ignorePattern } from '$lib/response/ignorepaths'
  import { readTitle, type BodyRead } from '$lib/response/readmarks'

  let {
    value,
    name,
    path,
    selected,
    query,
    onpick,
    depth = 0,
    all = null,
    deep = false,
    visible = null,
    folds = {},
    onfold,
    marks = null,
    only = false,
    fresh = false,
    inheritAdded = false,
    index = 0,
    onignore,
    reads = null,
    readsBelow = null,
    actions,
  }: {
    value: unknown
    name: string
    path: string
    selected: string
    query: string
    onpick: (path: string) => void
    depth?: number
    all?: boolean | null
    /** The body is small: every branch starts open. */
    deep?: boolean
    /** The paths a search keeps (jsonvalue.visiblePaths), worked out once for the whole tree; null shows everything. */
    visible?: Set<string> | null
    /** The branches the person opened or shut by hand, by path: what a branch starts as when the tree is drawn again. */
    folds?: Record<string, boolean>
    onfold?: (path: string, open: boolean) => void
    /** What changed since the last good response (lib/response/diffmarks): a mark in the margin, a tint and what the value was. */
    marks?: DiffMarks | null
    /** Only the marked rows and what holds them (`visible` has them); every branch that holds one is open. */
    only?: boolean
    /** The response has just arrived: the marks wash in. */
    fresh?: boolean
    /** A branch above is new, so everything in it is too. */
    inheritAdded?: boolean
    /** Which member of its parent this is: a response that arrives lets its rows in one after another, by depth and place. */
    index?: number
    /** Leaves this field out of the marks from now on (it changes on every send). */
    onignore?: (path: string) => void
    /** What reads each value (an extraction, a check, an outcome rule), by path (lib/response/readmarks): a small mark on the row. */
    reads?: Map<string, BodyRead[]> | null
    /** How many read values each branch holds, so a shut branch says it holds some. */
    readsBelow?: Map<string, number> | null
    /** What follows the picked row, on a line of its own under it (the pane's actions on the value): it adds no permanent row. */
    actions?: Snippet
  } = $props()

  // A container shows its first PAGE members and offers the rest, so a body of ten thousand rows is not ten thousand
  // elements at once. A member that is picked (a search hit, a path) is always inside what is shown.
  // Before: every child of every open node was mounted.
  const PAGE = 100
  let limit = $state(PAGE)

  const container = $derived(value !== null && typeof value === 'object')
  const entries = $derived(container ? Object.entries(value as object) : [])
  const memberPath = (k: string) => childPath(path, Array.isArray(value) ? Number(k) : k)
  // What changed here: this value's own mark (or the one of a new branch above it), the marks inside it, and what is gone from it.
  const ADDED: FieldMark = { kind: 'added', was: '', now: '' }
  const own = $derived(marks?.marks.get(path))
  const mark = $derived(own ?? (inheritAdded ? ADDED : undefined))
  const heldAdded = $derived(mark?.kind === 'added')
  const inside = $derived(marks?.below.get(path) ?? 0)
  const gone = $derived(marks?.gone.get(path) ?? [])
  // What the search keeps of the members (all of them without a search). What is new keeps everything in it.
  const kept = $derived(visible && !heldAdded ? entries.filter(([k]) => visible.has(memberPath(k))) : entries)
  // In the only-changes view the members that did not change are folded into one line that says how many they were,
  // where they were (a change keeps the lines around it in order). What is new keeps everything in it.
  type Item = { k: string; v: unknown } | { fold: number }
  const items = $derived.by<Item[]>(() => {
    if (!(only && marks && visible) || heldAdded) return kept.map(([k, v]) => ({ k, v }))
    const out: Item[] = []
    let run = 0
    const flush = () => {
      if (run) out.push({ fold: run })
      run = 0
    }
    for (const [k, v] of entries) {
      if (visible.has(memberPath(k))) {
        flush()
        out.push({ k, v })
      } else run += lineCount(v)
    }
    flush()
    return out
  })
  $effect(() => {
    if (!selected || !container) return
    const at = items.findIndex((it) => {
      if (!('k' in it)) return false
      const k = it.k
      const p = memberPath(k)
      return selected === p || selected.startsWith(p + '.') || selected.startsWith(p + '[')
    })
    if (at >= limit) limit = (Math.floor(at / PAGE) + 1) * PAGE
  })
  const isArray = $derived(Array.isArray(value))
  // A small body starts all open, a bigger one two levels deep, unless Expand all or Collapse all was used or the person
  // left it otherwise; a branch that holds a change opens too, so the change is not hidden in a fold.
  // Before: an 80 byte response showed `0: {2 keys}` and had to be clicked open to be read.
  let open = $derived(folds[path] ?? all ?? (deep || depth < 2 || inside > 0))
  // A search opens what matches, and so does the only-changes view.
  const shown = $derived(query || (only && !!marks) ? true : open)
  const preview = $derived(container ? (isArray ? `[${plural(entries.length, 'item')}]` : `{${plural(entries.length, 'key')}}`) : JSON.stringify(value))
  const kind = $derived(value === null ? 'null' : typeof value)
  // The pattern right-click can leave out of the marks ("$.items[*].id"): the root has none to ignore.
  const ignoreAs = $derived(depth > 0 ? ignorePattern(path) : null)
  // What reads this value, for the small mark after it, and how many read values a shut branch holds.
  const readers = $derived(reads?.get(path) ?? [])
  const readsInside = $derived(readsBelow?.get(path) ?? 0)
  // Right-click copies what the row holds or where it is, and leaves the field out of the comparisons.
  function menu(e: MouseEvent) {
    e.preventDefault()
    ui.openMenu(e.clientX, e.clientY, [
      { label: 'Copy value', run: () => void copy(valueText(value), valueName(path)) },
      { label: 'Copy path', run: () => void copy(path, 'the path') },
      ...(ignoreAs && onignore ? [{ label: `Ignore ${ignoreAs} in comparisons`, run: () => onignore(path) }] : []),
    ])
  }
</script>

{#if !visible || visible.has(path)}
  <div class="node" role="none">
    <!-- A tree row: the arrow keys move between the rows (ResponsePane handles them), Right opens and Left shuts. Only
         the picked row, or the first before anything is picked, is a tab stop. -->
    <div class="row" class:sel={selected === path} class:fresh={fresh && !!mark} class:arrive={fresh} style:--i={Math.min(depth + index, 22)} data-mark={mark?.kind} role="treeitem" aria-level={depth + 1} aria-selected={selected === path} aria-expanded={container ? shown : undefined}
      tabindex={selected === path || (!selected && depth === 0) ? 0 : -1} data-path={path} data-depth={depth} style:padding-left={`${depth * 14}px`}
      onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onpick(path) } }}>
      {#if mark && depth > 0}<span class="mk" aria-hidden="true">{markSymbol[mark.kind]}</span>{/if}
      <button class="twist" tabindex="-1" onclick={() => { open = !open; onfold?.(path, open) }} disabled={!container} aria-label={open ? 'Collapse' : 'Expand'}>{#if container}<Icon name={shown ? 'chevd' : 'chevr'} size="xs" />{/if}</button>
      <button class="label" tabindex="-1" onclick={() => onpick(path)} oncontextmenu={menu}>
        <span class="key">{name}</span><span class="colon">:</span>
        <span class="val {kind}">{preview}</span>
        {#if readers.length}<span class="reads" title={readTitle(readers)}><Icon name="eye" size="xs" /></span><span class="sr">({readTitle(readers)})</span>{:else if !shown && readsInside}<span class="reads below" title="{plural(readsInside, 'value')} in here read by the request"><Icon name="eye" size="xs" /></span>{/if}
        {#if !shown && inside}<span class="inside" title="{plural(inside, 'change')} inside">~ {inside}</span>{/if}
        {#if mark?.kind === 'changed' && mark.was}<span class="was" aria-hidden="true" title="The value in the last good response">was {mark.was}</span>{/if}
        {#if mark}<span class="sr">({markWords[mark.kind]}{mark.kind === 'changed' && mark.was ? `, was ${mark.was}` : ''})</span>{/if}
      </button>
      {#if !container && selected !== path}
        <!-- The way in to a check or an extraction, shown with the row's hover or focus: it picks the value, which opens the actions under it. -->
        <span class="try"><Button small variant="ghost" tabindex={-1} aria-label={`Check or extract ${path}`} style="min-height: 0; padding: 0 var(--sp-2); font-size: var(--fs-xs)" title="Check or extract this value: add an assertion, take it into a variable, or add an outcome" onclick={() => onpick(path)}>+ check / extract</Button></span>
      {/if}
      {#if own && onignore}
        <span class="ign"><Button small variant="ghost" tabindex={-1} aria-label={`Ignore ${path}`} style="min-height: 0; padding: 0 var(--sp-2); font-size: var(--fs-sm)" title="Ignore this field: leave it out of the marks from now on (an id or a time that changes on every send)" onclick={() => onignore(path)}>Ignore</Button></span>
      {/if}
    </div>
    {#if actions && selected === path}<div class="actions" role="none" style:padding-left={`${depth * 14}px`}>{@render actions()}</div>{/if}
    {#if container && shown}
      <div role="group">
        {#each items.slice(0, limit) as it, n ('k' in it ? it.k : `fold:${it.fold}:${items.indexOf(it)}`)}
          {#if 'k' in it}
            <JsonNode value={it.v} name={it.k} path={memberPath(it.k)} {selected} {query} {onpick} {all} {deep} {visible} {folds} {onfold} {marks} {only} {fresh} {onignore} {reads} {readsBelow} {actions} inheritAdded={heldAdded} index={n} depth={depth + 1} />
          {:else}
            <div class="fold" role="none" style:padding-left={`${(depth + 1) * 14 + 16}px`}>{foldText(it.fold)}</div>
          {/if}
        {/each}
        <!-- What was in the last good response and is not in this one stays where it was, struck through. -->
        {#if gone.length && !query}
          {#each gone as g (g.path)}
            <div class="row gone" class:fresh class:arrive={fresh} style:--i={Math.min(depth + 1 + index, 22)} role="treeitem" aria-level={depth + 2} aria-selected="false" tabindex="-1" data-path={g.path} data-depth={depth + 1} data-mark="removed" style:padding-left={`${(depth + 1) * 14}px`}>
              <span class="mk" aria-hidden="true">{markSymbol.removed}</span>
              <span class="twist"></span>
              <span class="label"><span class="key">{g.key}</span><span class="colon">:</span><span class="val">{g.mark.was}</span><span class="sr">({markWords.removed})</span></span>
              {#if onignore}<span class="ign"><Button small variant="ghost" tabindex={-1} aria-label={`Ignore ${g.path}`} style="min-height: 0; padding: 0 var(--sp-2); font-size: var(--fs-sm)" title="Ignore this field: leave it out of the marks from now on" onclick={() => onignore(g.path)}>Ignore</Button></span>{/if}
            </div>
          {/each}
        {/if}
        {#if items.length > limit}
          <div class="more" style:padding-left={`${(depth + 1) * 14 + 16}px`}>
            <Button small variant="link" onclick={() => (limit += PAGE)}>Show {Math.min(PAGE, items.length - limit)} more of {items.length - limit}</Button>
            <Button small variant="link" onclick={() => (limit = items.length)}>Show all</Button>
          </div>
        {/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .more { display: flex; gap: var(--sp-3); padding-top: var(--sp-0-5); }
  .row:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .row { position: relative; display: flex; align-items: baseline; gap: var(--sp-0-5); border-radius: var(--r-sm); }
  .row.sel { background: var(--tint-sel); }
  /* A change since the last good response: a symbol in the margin (so it never rests on colour alone), and a quiet tint. */
  .row[data-mark='changed'] { --mark: var(--warn); }
  .row[data-mark='added'] { --mark: var(--ok); }
  .row[data-mark='removed'] { --mark: var(--fail); --rest-in: 6%; --peak-in: 26%; }
  .row[data-mark] { --rest: var(--rest-in, 7%); --peak: var(--peak-in, 30%); background: color-mix(in srgb, var(--mark) var(--rest), transparent); }
  .row[data-mark].sel { background: var(--tint-sel); }
  /* Arriving (the mockup's "Send and see"): the rows of a new response let in one after another, and a marked row starts
     strong, holds, then settles to its quiet tint over six slow steps. Reduced motion runs each at once (app.css). */
  .row.arrive { animation: lnin var(--t-slow) var(--ease-out) both; animation-delay: calc(var(--i, 0) * 28ms); }
  .row.fresh { animation: lnin var(--t-slow) var(--ease-out) both, markwash var(--t-wash) var(--ease-out); animation-delay: calc(var(--i, 0) * 28ms), 0s; }
  @keyframes lnin { from { opacity: 0; transform: translateY(5px); } }
  @keyframes markwash { from, 45% { background: color-mix(in srgb, var(--mark) var(--peak), transparent); } }
  .mk { position: absolute; left: 1px; width: 12px; text-align: center; font-weight: var(--fw-bold); color: var(--mark); }
  .gone .label { text-decoration: line-through; text-decoration-color: var(--fail); opacity: 0.75; }
  .gone .val { color: var(--muted); }
  .fold { padding: 1px 0; color: var(--muted); font-size: var(--fs-sm); font-style: italic; }
  /* Something reads this value (an extraction, a check, an outcome rule): a quiet eye after it, so the marks of a change keep the margin. */
  .reads { flex: none; align-self: center; display: inline-flex; color: var(--accent); }
  .reads.below { opacity: 0.55; }
  .inside { flex: none; color: var(--warn); font: var(--fw-strong) var(--fs-xs) var(--font, system-ui); }
  .was { flex: none; max-width: 40%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); font-size: var(--fs-sm); text-decoration: line-through; opacity: 0; transition: opacity var(--t-fast) var(--ease-out); }
  .row:hover .was, .row:focus-within .was, .row.sel .was { opacity: 1; }
  /* The one-click Ignore: shown with the row's hover or focus, and taking no height of its own. */
  .ign { flex: none; align-self: center; display: flex; align-items: center; height: 0; opacity: 0; transition: opacity var(--t-fast) var(--ease-out); }
  .row:hover .ign, .row:focus-within .ign { opacity: 1; }
  /* The "+ check / extract" of a value: shown with the row's hover or focus, taking no height of its own. */
  .try { flex: none; align-self: center; display: flex; align-items: center; height: 0; opacity: 0; transition: opacity var(--t-fast) var(--ease-out); }
  .row:hover .try, .row:focus-within .try { opacity: 1; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  button { background: none; border: 0; color: inherit; font: inherit; padding: 0; text-align: left; }
  .twist { display: inline-flex; align-items: center; justify-content: center; width: 14px; color: var(--muted); }
  .label { display: flex; gap: var(--sp-1-5); flex: 1; min-width: 0; }
  .key { color: var(--accent); }
  .colon { color: var(--muted); }
  .val { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .val.string { color: var(--ok); }
  .val.number { color: var(--warn); }
  .val.boolean, .val.null { color: var(--literal); }
  .val.object { color: var(--muted); }
</style>
