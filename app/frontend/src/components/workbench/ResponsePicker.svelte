<script lang="ts">
  // The saved responses that can be asked about, by collection, with a filter. A row is a toggle: pressed is picked.
  import { groupChoices, rowCount } from '$lib/collection/workbench'
  import SearchField from '../ui/SearchField.svelte'
  import Icon from '../display/Icon.svelte'
  import type { WorkbenchChoice } from '$lib/app/types'

  let {
    choices,
    picked = [],
    full = false,
    onpick,
  }: {
    choices: WorkbenchChoice[]
    /** The ids of the picked ones. */
    picked?: string[]
    /** No more can be picked. */
    full?: boolean
    onpick: (c: WorkbenchChoice) => void
  } = $props()

  let filter = $state('')
  const groups = $derived(groupChoices(choices, filter))
</script>

<div class="picker">
  <SearchField bind:value={filter} label="Search responses" placeholder={`Search ${choices.length} ${choices.length === 1 ? 'response' : 'responses'}`} />
  <div class="list">
    {#each groups as g (g.collection)}
      <div role="group" aria-label={g.collection}>
        <p class="group">{g.collection}</p>
        {#each g.choices as c (c.id)}
          {@const on = picked.includes(c.id)}
          <button type="button" class="row" class:on aria-pressed={on} disabled={!on && full} title={c.path} onclick={() => onpick(c)}>
            <span class="name">{c.request || c.path}</span>
            <span class="meta">{rowCount(c.rows)} · {c.what}</span>
            {#if on}<Icon name="check" size="xs" />{/if}
          </button>
        {/each}
      </div>
    {:else}
      <p class="group">No response matches “{filter}”.</p>
    {/each}
  </div>
</div>

<style>
  .picker { display: flex; flex-direction: column; flex: 1; gap: var(--sp-2); min-height: 0; }
  .list { overflow: auto; min-height: 0; flex: 1; }
  .group { margin: var(--sp-2) 0 var(--sp-1); padding: 0 var(--sp-2); color: var(--muted); font-size: var(--fs-xs); font-weight: var(--fw-strong); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: var(--sp-2); align-items: center; width: 100%; text-align: left; background: none; border: 0; border-radius: var(--r-md); padding: var(--sp-1) var(--sp-2); color: var(--text); font: inherit; font-size: var(--fs-sm); }
  .row :global(svg.ic) { grid-column: 2; grid-row: 1 / span 2; }
  .row:hover:not(:disabled) { background: var(--tint-hover); }
  .row.on { background: var(--tint-sel); }
  .row:disabled { opacity: var(--op-disabled); }
  .name { font-weight: var(--fw-strong); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .meta { grid-column: 1; color: var(--muted); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
