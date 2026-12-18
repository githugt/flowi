<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import WorkspaceAvatar from '../display/WorkspaceAvatar.svelte'
  import { workspaceSeed } from '$lib/workspaces/persona'
  import { avatars, type PersonaAsk } from '$lib/workspaces/avatar.svelte'
  import { WorkspaceListService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'
  import { removalNote } from '$lib/workspaces/workspacetext'
  import { confirmSwitch, newWorkspace } from '$lib/workspaces/switching'
  import type { WorkspaceItem } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models.js'

  // Every workspace: which one is open, and to switch to another, rename one, make a new one, or remove one. A workspace
  // that was removed from the list keeps its folder, and is shown last with a way to bring it back.
  // Before: there was one workspace, and the sidebar's menu could only rename it.
  let items = $state<WorkspaceItem[]>([])
  let loaded = $state(false)
  // The row whose removal is being asked about, and whether its folder goes too.
  let removing = $state('')
  let withFiles = $state(false)
  let busy = $state(false)

  const visible = $derived(items.filter((w) => !w.hidden))
  const putAway = $derived(items.filter((w) => w.hidden))

  async function load() {
    try {
      items = (await WorkspaceListService.List()) ?? []
    } catch (e) {
      ui.toast(errorText(e), 'error')
    } finally {
      loaded = true
    }
  }
  $effect(() => {
    void avatars.changes // a character was chosen, here or from the sidebar
    if (ui.workspaces) void load()
  })

  const close = () => {
    ui.workspaces = false
    removing = ''
  }

  async function run(job: () => Promise<unknown>, done?: string) {
    busy = true
    try {
      await job()
      if (done) ui.toast(done)
      await load()
    } catch (e) {
      ui.toast(errorText(e), 'error')
    } finally {
      busy = false
    }
  }

  const rename = (w: WorkspaceItem) =>
    ui.prompt({
      title: 'Rename workspace',
      label: 'Name',
      initial: w.display,
      done: async (name) => {
        await WorkspaceListService.Rename(w.name, name)
        await load()
      },
    })

  const choosing = (w: WorkspaceItem): PersonaAsk => ({ name: w.name, display: w.display, seed: workspaceSeed(w.path, w.name), avatar: w.avatar })

  function startRemoving(w: WorkspaceItem) {
    removing = removing === w.name ? '' : w.name
    withFiles = false
  }

  async function remove(w: WorkspaceItem) {
    busy = true
    try {
      const r = await WorkspaceListService.Remove(w.name, withFiles)
      ui.toast(removalNote(r.display, r.files, r.trashed))
      removing = ''
      await load()
    } catch (e) {
      ui.toast(errorText(e), 'error')
    } finally {
      busy = false
    }
  }
</script>

{#if ui.workspaces}
  <Modal title="Workspaces" width={560} scroll onclose={close}>
    <p class="note">A workspace keeps your settings, environments, vault, drafts and trash, and the collections you opened in it. Flowi shows one at a time.</p>
    {#each visible as w (w.name)}
      <div class="row" class:open={w.open}>
        <WorkspaceAvatar seed={workspaceSeed(w.path, w.name)} avatar={w.avatar} size={28} />
        <div class="who">
          <strong>{w.display}</strong>
          <span class="muted" title={w.path}>{w.collections} {w.collections === 1 ? 'collection' : 'collections'} · {w.name}</span>
        </div>
        {#if w.open}<span class="badge">Open</span>{:else if w.next}<span class="badge next" title="Opens at the next start">Opens next</span>{/if}
        <span class="spacer"></span>
        {#if !w.open}<Button small disabled={busy} onclick={() => confirmSwitch(w)}>Switch</Button>{/if}
        <Button small variant="ghost" disabled={busy} title="The little character that stands for {w.display}" onclick={() => (ui.persona = choosing(w))}>Character…</Button>
        <Button small variant="ghost" disabled={busy} onclick={() => rename(w)}>Rename</Button>
        <Button small variant="ghost" danger disabled={busy || w.open} title={w.open ? 'Switch to another workspace first' : 'Take it out of the list'} onclick={() => startRemoving(w)}>Remove…</Button>
      </div>
      {#if removing === w.name}
        <div class="ask" role="group" aria-label="Remove {w.display}">
          <p>Remove <strong>{w.display}</strong> from the list? {withFiles ? '' : 'Its folder and everything in it stay on the disk, and you can bring it back.'}</p>
          <Checkbox checked={withFiles} onchange={(on) => (withFiles = on)} title="Also removes the folder: your environments, vault, drafts and run data in it">Also delete its files</Checkbox>
          {#if withFiles}<p class="warn">The folder goes to the system's trash. Where the system has none it is erased, and that cannot be undone.</p>{/if}
          <div class="buttons">
            <Button small variant="ghost" onclick={() => (removing = '')}>Cancel</Button>
            <Button small variant="danger" disabled={busy} onclick={() => void remove(w)}>{withFiles ? 'Remove and delete files' : 'Remove'}</Button>
          </div>
        </div>
      {/if}
    {:else}
      {#if loaded}<EmptyState icon="folder" title="No workspaces" hint="Make one with New workspace." compact />{/if}
    {/each}
    {#if putAway.length}
      <h4>Removed from the list</h4>
      {#each putAway as w (w.name)}
        <div class="row gone">
          <WorkspaceAvatar seed={workspaceSeed(w.path, w.name)} avatar={w.avatar} size={28} />
          <div class="who"><strong>{w.display}</strong><span class="muted" title={w.path}>{w.path}</span></div>
          <span class="spacer"></span>
          <Button small disabled={busy} onclick={() => run(() => WorkspaceListService.Restore(w.name), `${w.display} is listed again`)}>Bring back</Button>
        </div>
      {/each}
    {/if}
    {#snippet actions()}
      <Button onclick={() => newWorkspace(load)}>New workspace…</Button>
      <Button variant="primary" onclick={close}>Done</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .note { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-2); }
  .row { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-1); border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .row.open { background: var(--tint-hover); border-radius: var(--r-md); }
  .row.gone { opacity: 0.8; }
  .who { display: flex; flex-direction: column; min-width: 0; }
  .who strong { font-weight: var(--fw-strong); }
  .muted { color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .spacer { flex: 1; }
  .badge { padding: 0 var(--sp-2); border-radius: var(--r-pill); background: var(--info-t); color: var(--info); font-size: var(--fs-sm); white-space: nowrap; }
  .badge.next { background: var(--tint-hover); color: var(--muted); }
  .ask { margin: var(--sp-1) 0 var(--sp-2); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--line-strong); border-radius: var(--r-md); font-size: var(--fs-sm); display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .ask p { margin: 0; }
  .warn { color: var(--warn); }
  .buttons { display: flex; justify-content: flex-end; gap: var(--sp-2); }
  h4 { margin: var(--sp-3) 0 var(--sp-1); color: var(--muted); font-size: var(--fs-sm); font-weight: var(--fw-normal); }
</style>
