<script lang="ts">
  // A searchable list of the requests and flows of a collection, to pick what a block runs. One pick, or several in the
  // order they are picked (a number shows it), as the dialog that makes a notebook needs.
  import SearchField from '../ui/SearchField.svelte'
  import Verb from '../display/Verb.svelte'
  import type { NotebookTarget } from '$lib/app/types'
  import { targetKey, targetMatches } from '$lib/notebooks/targets'

  let {
    targets,
    picked = [],
    onpick,
    label = 'Requests and flows',
    focus = false,
  }: {
    targets: NotebookTarget[]
    /** Keys (see targetKey) of what is picked, in order; none for a list that makes one choice and closes. */
    picked?: string[]
    onpick: (t: NotebookTarget) => void
    label?: string
    focus?: boolean
  } = $props()

  let query = $state('')
  let field = $state<HTMLInputElement>()
  const shown = $derived(targets.filter((t) => targetMatches(t, query)))
  $effect(() => {
    if (focus) field?.focus()
  })
</script>

<div class="picker">
  <SearchField bind:value={query} bind:el={field} placeholder="Find a request or flow" {label} small />
  <ul role="listbox" aria-label={label} aria-multiselectable={picked.length > 0 || undefined}>
    {#each shown as t (targetKey(t))}
      {@const at = picked.indexOf(targetKey(t))}
      <li role="option" aria-selected={at >= 0}>
        <button type="button" class:on={at >= 0} onclick={() => onpick(t)}>
          {#if t.kind === 'flow'}<span class="flow">FLOW</span>{:else if t.method}<Verb verb={t.method} compact />{:else}<span class="flow">REQ</span>{/if}
          <span class="name">{t.label}</span>
          <code class="path">{t.path}</code>
          {#if at >= 0}<span class="order" aria-label={`Step ${at + 1}`}>{at + 1}</span>{/if}
        </button>
      </li>
    {:else}
      <li class="none" role="presentation">{targets.length ? 'Nothing matches.' : 'This collection has no requests or flows yet.'}</li>
    {/each}
  </ul>
</div>

<style>
  .picker { display: flex; flex-direction: column; gap: var(--sp-1-5); min-width: 0; }
  ul { list-style: none; margin: 0; padding: 0; max-height: 16rem; overflow: auto; display: flex; flex-direction: column; }
  button { display: flex; align-items: center; gap: var(--sp-2); width: 100%; height: var(--row-h); padding: 0 var(--sp-2); background: none; border: 0; border-radius: var(--r-md); color: var(--text); font: inherit; font-size: var(--fs-sm); text-align: left; cursor: default; }
  button:hover { background: var(--tint-hover); }
  button.on { background: var(--tint-sel); }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .flow { font-size: var(--fs-xs); font-weight: var(--fw-bold); color: var(--data); letter-spacing: var(--ls-wide); min-width: 3.2em; text-align: center; }
  .name { font-weight: var(--fw-strong); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .path { flex: 1; min-width: 0; color: var(--muted); font: var(--fs-sm) var(--mono); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; text-align: right; }
  .order { flex: none; width: 1.4em; height: 1.4em; border-radius: var(--r-pill); background: var(--accent); color: var(--on-accent); font-size: var(--fs-sm); display: inline-flex; align-items: center; justify-content: center; }
  .none { padding: var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
</style>
