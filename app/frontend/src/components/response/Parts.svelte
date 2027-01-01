<script lang="ts">
  import { folding } from '$lib/ui/motion'
  import type { PartView } from '$lib/app/types'
  import Code from '../code/Code.svelte'
  import { sensitiveValue } from '$lib/settings/sensitive'
  import { filterHeaders, isSetCookie, markHeaders, parseSetCookie, type MarkedRow } from '$lib/response/headerview'
  import { markSymbol, markWords } from '$lib/response/diffmarks'
  import type { Change } from '$lib/response/respdiff'
  import type { Found } from '$lib/response/textsearch'

  let {
    parts,
    changes = [],
    sheet = false,
    query = '',
    findIn,
    found = [],
    at = -1,
  }: {
    parts: PartView[]
    /** What changed in the headers since an earlier response: marked in the Headers table. */
    changes?: readonly Change[]
    /** The response's Headers tab: nothing folded, a rule between rows, values in the code face, filtered by `query`. */
    sheet?: boolean
    query?: string
    /** The part whose text a body search marks (the Text and Raw views), with the places found in it and the one at. */
    findIn?: PartView
    found?: readonly Found[]
    at?: number
  } = $props()
  const marked = $derived(changes.length > 0)
  // The filter of each headers table, by heading: shown only when a table is long enough to need one.
  let queries = $state<Record<string, string>>({})
  const filterFrom = 8
</script>

{#snippet rows(p: PartView)}
  {@const all = p.heading === 'Headers' ? markHeaders(p.rows ?? [], changes) : (p.rows ?? [])}
  {@const shown = filterHeaders(all, sheet ? query : (queries[p.heading] ?? ''))}
  {#if !sheet && p.heading === 'Headers' && all.length >= filterFrom}
    <div class="tools"><input type="search" placeholder="Filter headers" aria-label="Filter headers" bind:value={queries[p.heading]} /></div>
  {/if}
  <table class:marks={marked && p.heading === 'Headers'}>
    <tbody>
      {#each shown as r}
        {@const mark = 'mark' in r ? (r as MarkedRow).mark : undefined}
        <tr data-mark={mark?.kind}>
          <td class="k">{#if mark}<span class="mk" aria-hidden="true">{markSymbol[mark.kind]}</span><span class="sr">({markWords[mark.kind]})</span>{/if}{r.key}</td>
          <td class:sensitive={sensitiveValue(r.key, r.value)}>
            {#if isSetCookie(r)}
              {@const c = parseSetCookie(r.value)}
              {#if c.name}<strong>{c.name}</strong> = {c.value}{:else}{c.value}{/if}
              {#each c.attrs as a}<span class="attr">{a}</span>{/each}
            {:else}{r.value}{/if}
            {#if mark?.was && mark.kind === 'changed'}<span class="was" class:sensitive={sensitiveValue(r.key, mark.was)} title="The value in the compared response">was {mark.was}</span>{/if}
          </td>
        </tr>
      {/each}
      {#if shown.length === 0}<tr><td class="k" colspan="2">No header matches.</td></tr>{/if}
    </tbody>
  </table>
{/snippet}

{#each parts as p}
  <section class:sheet>
    {#if p.heading && !(sheet && p.heading === 'Headers')}<h5>{p.heading}</h5>{/if}
    {#if p.kind === 'lines'}
      {#each p.lines ?? [] as l}<div class="line">{l}</div>{/each}
    {:else if p.kind === 'table'}
      {#if p.collapsed && !sheet}
        <details use:folding>
          <summary>{p.rows?.length ?? 0} {p.rows?.length === 1 ? 'header' : 'headers'}</summary>
          {@render rows(p)}
        </details>
      {:else}
        {@render rows(p)}
      {/if}
    {:else}
      <Code text={p.code ?? ''} found={p === findIn ? found : []} at={p === findIn ? at : -1} />
    {/if}
  </section>
{/each}

<style>
  section { margin-bottom: var(--sp-2); }
  h5 { margin: 0 0 var(--sp-1); color: var(--muted); font-size: var(--fs-xs); font-weight: var(--fw-strong); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .line { font-family: var(--mono); font-size: var(--fs-sm); word-break: break-all; }
  table { border-collapse: collapse; width: 100%; font-size: var(--fs-sm); }
  /* Names and values are selected like text, to copy only what is needed. Before: the window's no-select rule covered
     them, so the one way out was a button that copied every header. */
  table, .line { -webkit-user-select: text; user-select: text; cursor: text; }
  td { padding: var(--sp-0-5) var(--sp-1-5) var(--sp-0-5) 0; vertical-align: top; word-break: break-all; }
  .tools { display: flex; margin: var(--sp-1) 0; }
  .tools input { flex: 1; min-width: 0; }
  .attr { display: inline-block; margin: 0 var(--sp-1) 0 var(--sp-1-5); padding: 0 var(--sp-1-5); border: 1px solid var(--line); border-radius: var(--r-sm, 4px); color: var(--muted); font-size: var(--fs-sm); }
  .k { color: var(--muted); white-space: nowrap; }
  /* The marks of the body tree: a symbol in the margin and a tint, amber changed, green new, red gone. The symbol and
     the old value are not part of what a selection copies. */
  tr[data-mark='changed'] { --mark: var(--warn); }
  tr[data-mark='added'] { --mark: var(--ok); }
  tr[data-mark='removed'] { --mark: var(--fail); }
  tr[data-mark] { background: color-mix(in srgb, var(--mark) 9%, transparent); }
  table.marks .k { padding-left: calc(var(--sp-3) + var(--sp-0-5)); position: relative; }
  .mk { position: absolute; left: 1px; width: 12px; text-align: center; font-weight: var(--fw-bold); color: var(--mark); }
  .mk, .was { -webkit-user-select: none; user-select: none; }
  .was { margin-left: var(--sp-2); color: var(--muted); font-size: var(--fs-sm); text-decoration: line-through; }
  tr[data-mark='removed'] td { text-decoration: line-through; text-decoration-color: var(--fail); color: var(--muted); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); user-select: none; }
  /* The Headers tab: the name column is as wide as the longest name, so a value sits beside its name. */
  .sheet { margin: 0; }
  .sheet h5 { margin: 0; padding: var(--sp-2) var(--sp-3) var(--sp-1); border-top: 1px solid var(--line); }
  .sheet td { padding: var(--sp-1) var(--sp-3); border-bottom: 1px solid var(--line); line-height: 1.6; }
  .sheet td.k { width: 1%; padding-right: var(--sp-4); }
  .sheet td:not(.k) { font-family: var(--mono); }
  .sheet tr:not([data-mark]):hover { background: var(--tint-hover); }
  .sheet table.marks .k { padding-left: var(--sp-4); }
  .sheet .mk { left: 3px; }
  .sheet tr[data-mark] td:first-child { box-shadow: inset 2px 0 0 var(--mark); }
</style>
