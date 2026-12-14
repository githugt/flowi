<script lang="ts">
  // The values that extract rows and set steps keep for later sends and runs (their "keep" setting), as they stand
  // now: where each is kept, what it holds, and a way to drop it. They live in memory, so they are gone when Flowi
  // closes. The page that shows it is re-made when a send ends, so it reads them again.
  import { onMount } from 'svelte'
  import { RequestService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'
  import Button from './Button.svelte'
  import IconButton from './IconButton.svelte'
  import { scopeLabel } from './lib/keep'

  let { node }: { node: string } = $props()

  interface Saved {
    name: string
    scope: string
    value: string
  }
  let values = $state<Saved[]>([])
  const load = async () => (values = (await RequestService.SavedValues(node)) as unknown as Saved[])
  onMount(load)

  async function forget(v: Saved) {
    await RequestService.ForgetSaved(node, v.scope, v.name)
    await load()
  }
  async function clear() {
    await RequestService.ClearSaved(node)
    await load()
  }
  const hasCollection = $derived(values.some((v) => v.scope !== 'global'))
</script>

<section class="saved" aria-label="Saved values">
  <h4>Saved values</h4>
  {#if !values.length}
    <p class="muted">Nothing is kept yet. Pick "Keep for the collection" (or another place) on an Extract row, then send: the value shows here and can be read as <code>{'{{name}}'}</code> by other requests.</p>
  {:else}
    <ul>
      {#each values as v (v.scope + ':' + v.name)}
        <li>
          <code class="n">{v.name}</code>
          <span class="scope">{scopeLabel(v.scope)}</span>
          <code class="v" title={v.value}>{v.value}</code>
          <IconButton icon="close" size="xs" danger label={`Forget ${v.name}`} onclick={() => forget(v)} />
        </li>
      {/each}
    </ul>
    <p class="muted">Kept in memory only: gone when Flowi closes.</p>
    {#if hasCollection}<Button variant="link" onclick={clear}>Forget this collection's values</Button>{/if}
  {/if}
</section>

<style>
  .saved { margin-top: calc(var(--sp-4) + var(--sp-0-5)); padding-top: var(--sp-3); border-top: 1px solid var(--line); }
  h4 { margin: 0 0 var(--sp-1-5); font-size: var(--fs-sm); }
  ul { list-style: none; margin: 0 0 var(--sp-1-5); padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  li { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; }
  .n { font-family: var(--mono); font-size: var(--fs-sm); }
  .scope { font-size: var(--fs-sm); color: var(--muted); border: 1px solid var(--line); border-radius: var(--r-sm); padding: 0 var(--sp-1-5); white-space: nowrap; }
  .v { font-family: var(--mono); font-size: var(--fs-sm); color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; flex: 1; }
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1-5); }
</style>
