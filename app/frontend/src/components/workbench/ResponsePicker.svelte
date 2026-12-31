<script lang="ts">
  // The saved responses that can be asked about, newest first: the requests that answered last to begin with, or one
  // collection's, or all of them, narrowed by words, the lists ahead of the answers that are a single row. A row is a
  // toggle: pressed is picked.
  // Before: one grey list of every collection, then a chip for each collection, which many collections turned into rows
  // of chips that pushed the responses out of sight.
  import { coverOf } from '$lib/collection/covers'
  import Verb from '../display/Verb.svelte'
  import { RECENT, choiceCollections, pickerChoices, rowCount } from '$lib/collection/workbench'
  import SearchField from '../ui/SearchField.svelte'
  import Select from '../ui/Select.svelte'
  import Icon from '../display/Icon.svelte'
  import Pill from '../display/Pill.svelte'
  import type { WorkbenchChoice } from '$lib/app/types'

  let {
    choices,
    picked = [],
    full = false,
    from = $bindable(RECENT),
    onpick,
  }: {
    choices: WorkbenchChoice[]
    /** The ids of the picked ones. */
    picked?: string[]
    /** No more can be picked. */
    full?: boolean
    /** What the list is narrowed to: RECENT, a collection's id, or "" for all. */
    from?: string
    onpick: (c: WorkbenchChoice) => void
  } = $props()

  let filter = $state('')
  let opened = $state(false)
  const collections = $derived(choiceCollections(choices))
  // A collection with nothing left to offer narrows to nothing, so the list goes back to the recent ones.
  const chosen = $derived(from === '' || collections.some((c) => c.id === from) ? from : RECENT)
  const narrowed = $derived(collections.find((c) => c.id === chosen))
  const recent = $derived(choices.filter((c) => c.recent).length)
  const searching = $derived(!!filter.trim())
  const found = $derived(pickerChoices(choices, filter, chosen))
  // The single answers are folded away behind the lists, unless words are being looked for or there is nothing else.
  const singles = $derived(opened || !!filter.trim() || !found.lists.length || found.singles.some((c) => picked.includes(c.id)))
</script>

{#snippet line(c: WorkbenchChoice)}
  {@const on = picked.includes(c.id)}
  <button type="button" class="choice" class:on style:--c={coverOf(c.collectionId)} aria-pressed={on} disabled={!on && full} title={c.path} onclick={() => onpick(c)}>
    <span class="verb">{#if c.verb}<Verb verb={c.verb} short />{/if}</span>
    <span class="name">
      <b>{c.request || c.path}</b>
      <span class="where"><i aria-hidden="true"></i>{c.collection}{c.folder ? ` › ${c.folder}` : ''}<span class="kept"> · {c.kept}</span></span>
    </span>
    <span class="rows">{rowCount(c.rows)}</span>
    <span class="status">{#if c.status}<Pill tone={c.status < 400 ? 'var(--c-green)' : 'var(--fail)'}>{c.status}</Pill>{/if}</span>
    <span class="ago">{c.ago}</span>
    <span class="tick">{#if on}<Icon name="check" size="xs" />{/if}</span>
  </button>
{/snippet}

<div class="picker">
  <SearchField bind:value={filter} label="Search responses" placeholder={`Search ${choices.length} ${choices.length === 1 ? 'response' : 'responses'}`} />
  <div class="from" role="group" aria-label="Which responses">
    <button type="button" class="chip" class:on={chosen === RECENT} aria-pressed={chosen === RECENT} onclick={() => (from = RECENT)}>Recent <em>{recent}</em></button>
    <button type="button" class="chip" class:on={chosen === ''} aria-pressed={chosen === ''} onclick={() => (from = '')}>All <em>{choices.length}</em></button>
    {#if collections.length > 1}
      <span class="one" class:on={!!narrowed} style:--c={narrowed ? coverOf(narrowed.id) : undefined}>
        <i aria-hidden="true"></i>
        <Select size="sm" fill label="Collection" value={narrowed?.id ?? ''} onchange={(e) => (from = e.currentTarget.value || RECENT)}>
          <option value="">{collections.length} collections…</option>
          {#each collections as col (col.id)}<option value={col.id}>{col.name} ({col.count})</option>{/each}
        </Select>
      </span>
    {/if}
  </div>
  {#if searching && chosen === RECENT}<p class="scope" role="status">Searching all responses, not only recent ones.</p>{/if}
  <div class="list">
    {#if found.lists.length}
      <div role="group" aria-label="Lists">
        <p class="group">Lists <span>rows to filter, group and total</span></p>
        {#each found.lists as c (c.id)}{@render line(c)}{/each}
      </div>
    {/if}
    {#if found.singles.length}
      <div role="group" aria-label="Single records">
        <button type="button" class="group fold" aria-expanded={singles} onclick={() => (opened = !singles)}><Icon name={singles ? 'chevd' : 'chevr'} size="xs" /> Single records <em>{found.singles.length}</em> <span>one row each</span></button>
        {#if singles}{#each found.singles as c (c.id)}{@render line(c)}{/each}{/if}
      </div>
    {/if}
    {#if !found.lists.length && !found.singles.length}
      <p class="group">No response matches “{filter}”.</p>
    {/if}
  </div>
</div>

<style>
  .picker { display: flex; flex-direction: column; flex: 1; gap: var(--sp-2-5); min-height: 0; container-type: inline-size; }
  .from { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1-5); }
  .one { display: inline-flex; align-items: center; gap: var(--sp-1-5); flex: 1; min-width: 10em; max-width: 20em; }
  .one:not(.on) i { display: none; }
  .scope { margin: 0; padding: 0 var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
  .chip { display: inline-flex; align-items: center; gap: var(--sp-1-5); padding: var(--sp-1) var(--sp-2-5); border-radius: var(--r-pill); border: 1px solid var(--line); background: none; color: var(--text); font: inherit; font-size: var(--fs-sm); cursor: pointer; }
  .chip.on { border-color: var(--c, var(--accent)); background: color-mix(in srgb, var(--c, var(--accent)) 20%, transparent); font-weight: var(--fw-strong); }
  i { width: 8px; height: 8px; flex: none; border-radius: var(--r-pill); background: var(--c); }
  em { font-style: normal; font-weight: var(--fw-bold); color: var(--muted); font-size: var(--fs-xs); }
  .list { overflow: auto; min-height: 0; flex: 1; }
  .group { display: flex; align-items: baseline; gap: var(--sp-1-5); margin: var(--sp-2) 0 var(--sp-1); padding: 0 var(--sp-2); color: var(--text); font-size: var(--fs-xs); font-weight: var(--fw-bold); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .group span { color: var(--muted); font-weight: normal; text-transform: none; letter-spacing: normal; }
  .fold { width: 100%; white-space: nowrap; align-items: center; background: none; border: 0; cursor: pointer; font-family: inherit; padding-block: var(--sp-1-5); }
  .choice { display: grid; grid-template-columns: 6.4em minmax(0, 1fr) 5.5em 3.6em 6.5em 1em; column-gap: var(--sp-2-5); align-items: center; width: 100%; text-align: left; background: none; border: 0; border-bottom: 1px solid var(--line); padding: var(--sp-2); color: var(--text); font: inherit; font-size: var(--fs-sm); cursor: pointer; }
  .choice:hover:not(:disabled) { background: color-mix(in srgb, var(--c) 12%, transparent); }
  .choice.on { background: color-mix(in srgb, var(--c) 20%, transparent); box-shadow: inset 3px 0 0 var(--c); }
  .choice:disabled { opacity: var(--op-disabled); }
  .verb { display: flex; justify-content: center; }
  .name { display: flex; flex-direction: column; min-width: 0; }
  .name b, .where { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .name b { font-size: var(--fs-md); }
  .where { color: var(--muted); }
  .where i { display: inline-block; margin-right: var(--sp-1-5); }
  .rows { font-weight: var(--fw-strong); text-align: right; white-space: nowrap; }
  .ago { color: var(--muted); text-align: right; white-space: nowrap; }
  /* The narrow column beside Custom SQL keeps the verb, the name and the row count. */
  @container (max-width: 420px) {
    .choice { grid-template-columns: 5.6em minmax(0, 1fr) auto; column-gap: var(--sp-1-5); padding-inline: var(--sp-1); }
    .fold span { display: none; }
    .status, .ago, .tick, .kept { display: none; }
  }
</style>
