<script lang="ts">
  // What was deleted from a collection, and drafts (try-out requests and flows of the Scratch) that sat unused, wait here;
  // each can be put back or deleted for good, with a question first.
  import { errorText } from '$lib/app/errors'
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { TrashService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import type { TrashItem, TrashView } from '$lib/app/types'
  import { agoText } from '$lib/format/ago'
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Icon from '../display/Icon.svelte'
  import Ring from '../display/Ring.svelte'
  import Tile from '../display/Tile.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import TrashSettings from './TrashSettings.svelte'

  let view = $state<TrashView>({ items: [], after: '', purge: '' })

  onMount(() => live<TrashView>('trash', () => TrashService.State(), (v) => (view = v)))

  const LOOKS: Record<string, { icon: string; tone: string }> = {
    request: { icon: 'file', tone: 'var(--c-blue)' },
    flow: { icon: 'layers', tone: 'var(--c-purple)' },
    folder: { icon: 'folder', tone: 'var(--c-amber)' },
    notebook: { icon: 'file', tone: 'var(--c-green)' },
    collection: { icon: 'folder', tone: 'var(--c-teal)' },
  }
  const look = (kind: string) => LOOKS[kind] ?? LOOKS.request
  const nameOf = (it: TrashItem) => it.name || it.path
  const groups = $derived(['Today', 'Earlier'].map((day) => ({ day, items: view.items.filter((i) => i.day === day) })).filter((g) => g.items.length))
  const count = $derived(`${view.items.length} ${view.items.length === 1 ? 'item' : 'items'}`)
  const sub = $derived(`${count} · ${view.purge ? `deleted for good after ${view.purge}` : 'kept until you delete them'}`)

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

  function more(e: MouseEvent, it: TrashItem) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    ui.openMenu(r.right - 170, r.bottom + 4, [{ label: 'Delete for good…', run: () => remove(it.id, nameOf(it)) }])
  }
</script>

<ToolPage title="Trash" {sub} tone="var(--c-red)">
  {#snippet actions()}
    <Button disabled={!view.items.length} onclick={restoreAll}><Icon name="undo" size="sm" />Put all back</Button>
    <Button variant="danger" disabled={!view.items.length} onclick={empty}><Icon name="trash" size="sm" />Empty trash…</Button>
  {/snippet}

  {#if view.error}<p class="banner bad" role="alert">{view.error}</p>{/if}

  <div class="split s21">
    <div class="col">
      {#each groups as g (g.day)}
        <h4>{g.day}</h4>
        {#each g.items as it (it.id)}
          <div class="card row between lift">
            <div class="row grow">
              <Tile icon={look(it.kind).icon} tone={look(it.kind).tone} size={36} />
              <div class="grow">
                <b>{nameOf(it)}</b>
                <small title={`Was ${it.path}${it.from ? ` from ${it.from}` : ''}, moved ${agoText(it.at, new Date())}`}>{it.where} · {it.what}</small>
                {#if it.landsNote}<small class="landsnote">{it.landsNote}</small>{/if}
              </div>
            </div>
            <div class="row">
              {#if it.daysLeft >= 0}
                <Ring pct={it.left} tone={it.daysLeft < 7 ? 'var(--fail)' : 'var(--c-green)'} label={`${it.daysLeft}d`} size={38} />
              {/if}
              <Button title={it.landsNote || `Puts it back in ${it.lands}`} onclick={() => restore(it.id)}><Icon name="undo" size="sm" />Put back</Button>
              <IconButton icon="more" label={`More for ${nameOf(it)}`} aria-haspopup="menu" onclick={(e) => more(e, it)} />
            </div>
          </div>
        {/each}
      {:else}
        <EmptyState icon="trash" title="The trash is empty" hint="What you delete waits here until you remove it for good." compact />
      {/each}
    </div>
    <div class="col">
      <TrashSettings card />
      <div class="card row">
        <Tile icon="seal" tone="var(--c-green)" size={32} />
        <small>{view.purge ? 'Nothing leaves for good until its days run out or you delete it.' : 'Nothing leaves for good until you delete it.'}</small>
      </div>
    </div>
  </div>
</ToolPage>

<style>
  .landsnote { color: var(--warn-text); }
</style>
