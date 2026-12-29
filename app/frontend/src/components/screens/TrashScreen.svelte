<script lang="ts">
  import ScreenPage from '../display/ScreenPage.svelte'
  // What was deleted from a collection, and drafts (try-out requests and flows of the Scratch) that sat unused, wait here;
  // each can be put back or deleted for good, with a question first.
  import EmptyState from '../display/EmptyState.svelte'
  import { errorText } from '$lib/app/errors'
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { TrashService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import type { TrashView } from '$lib/app/types'
  import { agoText } from '$lib/format/ago'
  import Button from '../ui/Button.svelte'
  import TrashSettings from './TrashSettings.svelte'

  let view = $state<TrashView>({ items: [], after: '' })

  onMount(() => live<TrashView>('trash', () => TrashService.State(), (v) => (view = v)))

  async function restore(id: string) {
    const it = view.items.find((x) => x.id === id)
    try {
      const path = await TrashService.Restore(id)
      ui.toast(it?.kind === 'collection' ? `Put back the draft collection ${path}` : `Put back in ${it?.lands || 'the Drafts'} as ${path}`)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  // Every item goes back; the count of the ones that could not is said once.
  async function restoreAll() {
    let failed = 0
    for (const it of [...view.items]) {
      try {
        await TrashService.Restore(it.id)
      } catch {
        failed++
      }
    }
    ui.toast(failed ? `${failed} could not be put back` : 'Put everything back', failed ? 'error' : 'info')
  }

  function remove(id: string, name: string) {
    ui.confirm('Delete for good', `Delete "${name}" for good? This cannot be undone.`, async () => {
      const problem = (await TrashService.Delete(id)) as string
      if (problem) ui.toast(problem, 'error')
    })
  }

  function empty() {
    ui.confirm('Empty the trash', `Delete all ${view.items.length} items for good? This cannot be undone.`, async () => {
      const problem = (await TrashService.Empty()) as string
      if (problem) ui.toast(problem, 'error')
    }, 'Empty')
  }
</script>

<ScreenPage>
  <p class="note">
    A request, a flow, a notebook, a folder or a draft collection you delete is moved here, and Put back returns it to where it was. Drafts that the rules below move out of the Drafts come here too. What is here stays until you delete it or the time set below has passed.
  </p>
  <TrashSettings />
  <div class="bar"><strong>{view.items.length} {view.items.length === 1 ? 'item' : 'items'}</strong><span class="spacer"></span><Button small disabled={!view.items.length} onclick={restoreAll}>Put all back</Button> <Button small disabled={!view.items.length} onclick={empty}>Empty the trash…</Button></div>
  {#if view.error}<p class="err">{view.error}</p>{/if}
  {#each view.items as it (it.id)}
    <div class="row">
      <span class="kind">{it.kind}</span>
      <strong>{it.name || it.path}</strong>
      <span class="muted">{it.path}</span>
      {#if it.from}<span class="muted" title="The collection it was deleted from">from {it.from}</span>{/if}
      {#if it.landsNote}<span class="landsnote">{it.landsNote}</span>{/if}
      <span class="muted at" title={it.at}>moved {agoText(it.at, new Date())}</span>
      <span class="spacer"></span>
      <Button small title={it.landsNote || `Puts it back in ${it.lands}`} onclick={() => restore(it.id)}>Put back</Button>
      <Button small variant="danger" onclick={() => remove(it.id, it.name || it.path)}>Delete…</Button>
    </div>
  {:else}
    <EmptyState icon="trash" title="The trash is empty" hint="What you delete waits here until you remove it for good." compact />
  {/each}
</ScreenPage>

<style>
  .note, .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1-5); }
  .bar { display: flex; align-items: center; margin: var(--sp-2-5) 0 var(--sp-1-5); }
  .row { display: flex; align-items: center; gap: var(--sp-2-5); padding: var(--sp-1-5) var(--sp-1); border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .kind { font-size: var(--fs-sm); border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-2); color: var(--muted); }
  .at { white-space: nowrap; }
  .landsnote { color: var(--warn); font-size: var(--fs-sm); }
</style>
