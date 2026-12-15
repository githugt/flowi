<script lang="ts">
  import { listKeyTarget } from '$lib/keys/listkeys'
  import { contains } from '$lib/format/fold'
  import { isEnter } from '$lib/keys/enterkey'
  import Modal from '../ui/Modal.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import Button from '../ui/Button.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  // Move to…: where one or more requests go, any collection or request folder. The old "Rename / move"
  // asked only for a path, inside the request's own collection.
  import { WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { app } from '$lib/app/app.svelte'
  import { moveRequests } from '$lib/tree/move'
  import type { MoveTarget } from '$lib/app/types'

  let targets = $state<MoveTarget[]>([])
  let query = $state('')
  let chosen = $state('')
  let filter = $state<HTMLInputElement>()

  const ids = $derived(ui.moving)
  const flows = $derived(!!ids?.length && ids.every((id) => app.find(id)?.kind === 'flow'))
  $effect(() => {
    if (!ids) return
    query = ''
    chosen = ''
    // A flow stays in its collection (its steps refer to requests there): it is offered that collection and its flow folders.
    ;(flows ? WorkspaceService.FlowPlaces(ids[0]) : WorkspaceService.MoveTargets()).then((t) => (targets = t))
    queueMicrotask(() => filter?.focus())
  })

  const shown = $derived.by(() => {
    const q = query.trim()
    return q ? targets.filter((t) => contains(t.label, q)) : targets
  })
  const title = $derived(flows ? (ids!.length > 1 ? `Move ${ids!.length} flows` : 'Move flow') : ids && ids.length > 1 ? `Move ${ids.length} requests` : 'Move request')

  function close() {
    ui.moving = null
  }
  async function move() {
    const go = ids
    close()
    if (go && chosen) await moveRequests(go, chosen)
  }
  function keys(e: KeyboardEvent) {
    if (e.key === 'Escape') close()
    else if (isEnter(e) && chosen) move()
    else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      const i = shown.findIndex((t) => t.row === chosen)
      const next = shown[listKeyTarget(e.key, i, shown.length)!]
      if (next) chosen = next.row
    } else return
    e.preventDefault()
  }
</script>

{#if ids}
  <Modal {title} onclose={close} onkeydown={keys}>
      <p class="muted-note">{flows ? 'To its collection, or a folder of the flows. A flow stays in its collection: its steps refer to requests there.' : 'To a collection, or a folder of its requests. Each request keeps its name.'}</p>
      <SearchField bind:el={filter} bind:value={query} label="Filter places" />
      <div class="list" role="listbox" aria-label="Places">
        {#each shown as t (t.row)}
          <button type="button" role="option" aria-selected={chosen === t.row} class:on={chosen === t.row} class:top={t.depth === 0}
            style:padding-left={`${10 + (query ? 0 : t.depth * 16)}px`} onclick={() => (chosen = t.row)} ondblclick={() => { chosen = t.row; move() }}>
            {query ? t.label : t.label.split(' / ').pop()}{#if t.draft}<span class="tag">draft</span>{/if}
          </button>
        {:else}
          <EmptyState kind="filtered" compact {query} onclear={() => (query = '')} />
        {/each}
      </div>
    {#snippet actions()}
      <Button type="button" onclick={close}>Cancel</Button>
      <Button type="button" variant="primary" disabled={!chosen} onclick={move}>Move</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .list { flex: 1; min-height: 120px; max-height: 340px; overflow: auto; border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-1); background: var(--bg); }
  .list button { width: 100%; display: flex; align-items: center; gap: var(--sp-1-5); text-align: left; background: none; border: 0; border-radius: var(--r-sm); color: var(--text); font: inherit; padding-block: var(--sp-1); padding-right: var(--sp-2-5); }
  .list button:hover { background: var(--tint-hover); }
  .list button.on { background: var(--tint-sel); }
  .list button.top { font-weight: var(--fw-strong); }
  .tag { margin-left: auto; color: var(--muted); font-size: var(--fs-sm); font-weight: var(--fw-normal); }
</style>
