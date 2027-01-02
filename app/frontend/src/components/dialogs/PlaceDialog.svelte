<script lang="ts">
  import { untrack } from 'svelte'
  import Field from '../ui/Field.svelte'
  import { listKeyTarget } from '$lib/keys/listkeys'
  import { contains } from '$lib/format/fold'
  import { isEnter } from '$lib/keys/enterkey'
  import Modal from '../ui/Modal.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Button from '../ui/Button.svelte'
  // Where it goes: one chooser for New request, New message request, New gRPC request, New flow, Save and
  // the importer. A searchable tree of collections and the folders in them (the Move dialog's list); a
  // collection or a folder can be made here, so nobody has to leave the dialog to have somewhere to put it.
  import { WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import Dropdown from '../ui/Dropdown.svelte'
  import { protocolVerb } from '$lib/ui/verbs'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import type { MoveTarget } from '$lib/app/types'

  let all = $state<MoveTarget[]>([])
  let query = $state('')
  let chosen = $state('')
  let name = $state('')
  let protocol = $state('')
  let making = $state<'collection' | 'folder' | null>(null)
  let madeName = $state('')
  let nameBox = $state<HTMLInputElement>()
  let filter = $state<HTMLInputElement>()
  let madeBox = $state<HTMLInputElement>()

  const d = $derived(ui.place)
  // Set up when the dialog is asked for, and only then. Before: it also ran when the sidebar's tree changed, so making a
  // collection here put the suggested name back over the one typed.
  $effect(() => {
    const asked = d
    if (!asked) return
    untrack(() => {
      query = ''
      chosen = ''
      making = asked.make ?? null
      madeName = ''
      name = asked.name?.initial ?? ''
      protocol = asked.protocols?.[0]?.id ?? ''
      load(asked.row ?? app.tree?.selected ?? '')
      queueMicrotask(() => (nameBox ?? filter)?.select())
    })
  })

  const targets = $derived(d?.collectionsOnly ? all.filter((t) => t.depth === 0) : all)
  const shown = $derived.by(() => {
    const q = query.trim()
    return q ? targets.filter((t) => contains(t.label, q)) : targets
  })
  const place = $derived(targets.find((t) => t.row === chosen))
  const ready = $derived(!!place && (!d?.name?.required || name.trim() !== ''))

  async function load(pick: string) {
    const offered = (await WorkspaceService.PlaceTargets(d?.tree ?? 'requests'))
    const list = without(offered, d?.omit)
    all = list
    const there = (row: string) => list.some((t) => t.row === row)
    chosen = there(pick) ? pick : there(chosen) ? chosen : (list[0]?.row ?? '')
  }

  // A collection's folders are listed after it, one level or more in.
  function without(list: MoveTarget[], collection?: string): MoveTarget[] {
    let inside = false
    return list.filter((t) => {
      if (t.depth === 0) inside = t.row === collection
      return !inside
    })
  }

  function close() {
    ui.place = null
  }
  function accept() {
    if (!d || !ready) return
    const done = d.done
    const args = [chosen, name, protocol] as const
    close()
    done(...args)
  }

  async function startMaking(what: 'collection' | 'folder') {
    making = what
    madeName = ''
    queueMicrotask(() => madeBox?.focus())
  }
  async function make() {
    if (!making || madeName.trim() === '') return
    const row = making === 'collection' ? await WorkspaceService.NewPlaceCollection(madeName) : await WorkspaceService.NewPlaceFolder(chosen, d?.tree ?? 'requests', madeName)
    making = null
    if (row) await load(row)
  }

  function keys(e: KeyboardEvent) {
    const typing = e.target instanceof HTMLInputElement
    if (e.key === 'Escape') {
      if (making) making = null
      else close()
    } else if (isEnter(e) && making) make()
    else if (isEnter(e) && (!typing || e.target !== filter)) accept()
    else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      const i = shown.findIndex((t) => t.row === chosen)
      const next = shown[listKeyTarget(e.key, i, shown.length)!]
      if (next) chosen = next.row
    } else return
    e.preventDefault()
  }
</script>

{#if d}
  <Modal title={d.title} width={440} maxHeight="86vh" layer="above" onclose={close} onkeydown={keys}>
      {#if d.note}<p class="muted-note">{d.note}</p>{/if}
      {#if d.name}
        <Field label={`${d.name.label}`}>
          <TextInput bind:el={nameBox} bind:value={name} label={d.name.label} />
        </Field>
      {/if}
      {#if d.protocols}
        <Field label={`${d.protocolsLabel ?? 'Protocol'}`}>
          <Dropdown pill title="Protocol" options={d.protocols.map((p) => ({ value: p.id, label: p.label, tone: protocolVerb(p.id) }))} value={protocol} onpick={(p) => (protocol = p)} />
        </Field>
      {/if}
      <div class="where">
        <span class="label">{d.collectionsOnly ? 'Collection' : 'Collection or folder'}</span>
        <span class="make">
          <Button type="button" onclick={() => startMaking('collection')}>New collection</Button>
          {#if !d.collectionsOnly}<Button type="button" disabled={!chosen} onclick={() => startMaking('folder')} title={chosen ? 'Inside the chosen place' : 'Choose a collection first'}>New folder</Button>{/if}
        </span>
      </div>
      {#if making}
        <div class="making">
          <TextInput bind:el={madeBox} bind:value={madeName} placeholder={making === 'collection' ? 'Collection name' : `Folder name, inside ${place?.label.split(' / ').pop() ?? ''}`} label={making === 'collection' ? 'New collection name' : 'New folder name'} style="flex: 1" />
          <Button type="button" variant="primary" disabled={madeName.trim() === ''} onclick={make}>Create</Button>
          <Button type="button" onclick={() => (making = null)}>Cancel</Button>
        </div>
      {/if}
      <input bind:this={filter} type="search" placeholder="Search" bind:value={query} spellcheck="false" aria-label="Search places" />
      <div class="list" role="listbox" aria-label="Places">
        {#each shown as t (t.row)}
          <button type="button" role="option" aria-selected={chosen === t.row} class:on={chosen === t.row} class:top={t.depth === 0}
            style:padding-left={`${10 + (query ? 0 : t.depth * 16)}px`} onclick={() => (chosen = t.row)} ondblclick={() => { chosen = t.row; accept() }}>
            {query ? t.label : t.label.split(' / ').pop()}{#if t.draft}<span class="tag">draft</span>{/if}
          </button>
        {:else}
          <p class="muted-note empty">{all.length ? 'No place matches.' : 'No collection yet. Use New collection above.'}</p>
        {/each}
      </div>
      {#if place && d.name}<p class="muted-note at">Goes to <strong>{place.label}</strong> as <code>{name.trim() || 'untitled'}</code></p>{/if}
    {#snippet actions()}
      <Button type="button" onclick={close}>Cancel</Button>
      <Button type="button" variant="primary" disabled={!ready} onclick={accept}>{d.action}</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .at code { font: var(--fs-sm) var(--mono); }
  input:focus { border-color: var(--accent); }
  .where { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
  .make { display: flex; gap: var(--sp-1-5); }
  .making { display: flex; gap: var(--sp-1-5); }
  .list { flex: 1; min-height: 120px; max-height: 280px; overflow: auto; border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-1); background: var(--bg); }
  .list button { width: 100%; display: flex; align-items: center; gap: var(--sp-1-5); text-align: left; background: none; border: 0; border-radius: var(--r-sm); color: var(--text); font: inherit; padding-block: var(--sp-1); padding-right: var(--sp-2-5); }
  .list button:hover { background: var(--tint-hover); }
  .list button.on { background: var(--tint-sel); }
  .list button.top { font-weight: var(--fw-strong); }
  .tag { margin-left: auto; color: var(--muted); font-size: var(--fs-sm); font-weight: var(--fw-normal); }
  .empty { padding: var(--sp-2); }
</style>
