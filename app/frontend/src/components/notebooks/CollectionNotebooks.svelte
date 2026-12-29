<script lang="ts">
  // The collection page's Notebooks tab: the notebooks this collection has, with a way in and a way to make one. The
  // sidebar lists them too; this is where a person who is looking at the collection finds out they exist.
  import { onMount } from 'svelte'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { notebooks } from '$lib/notebooks/notebooks.svelte'
  import { notebookNode } from '$lib/notebooks/notebooks'
  import Button from '../ui/Button.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Icon from '../display/Icon.svelte'

  let { collection }: { collection: string } = $props()

  onMount(() => notebooks.start())
  const list = $derived(notebooks.view.scopes.find((s) => s.scope === collection)?.notebooks ?? [])
  const make = () => (ui.newNotebook = { scope: collection })
</script>

<section>
  <h3>Notebooks{#if list.length}&nbsp;<span class="muted">({list.length})</span>{/if}</h3>
  <p class="muted">A notebook is a page that explains something with requests and flows you can run in it: a runbook, an onboarding guide, a "how do I call this". It is a Markdown file in this collection's <code>notebooks</code> folder, so it is shared with the collection.</p>
  {#if list.length}
    <ul class="rows">
      {#each list as n (n.name)}
        <li>
          <Icon name="docs" size="sm" />
          <Button variant="link" onclick={() => app.openScreen(notebookNode(collection, n.name), n.name)}>{n.name}</Button>
          <span class="muted">{n.blocks} {n.blocks === 1 ? 'block' : 'blocks'}</span>
          {#if n.problems}<span class="warn">{n.problems} cannot run</span>{/if}
        </li>
      {/each}
    </ul>
    <Button onclick={make}><Icon name="plus" size="xs" /> New notebook</Button>
  {:else}
    <EmptyState icon="docs" title="No notebooks yet" hint="Start one from a request or two, or from a blank page." compact>
      <Button variant="primary" onclick={make}>New notebook…</Button>
    </EmptyState>
  {/if}
</section>

<style>
  .muted { color: var(--muted); }
  .rows { list-style: none; margin: var(--sp-2) 0 var(--sp-3); padding: 0; display: flex; flex-direction: column; }
  .rows li { display: flex; align-items: center; gap: var(--sp-2); min-height: var(--row-h); border-bottom: 1px solid var(--line); }
  .rows :global(svg) { color: var(--muted); }
  .warn { color: var(--warn); font-size: var(--fs-sm); }
  code { font: var(--fs-sm) var(--mono); }
</style>
