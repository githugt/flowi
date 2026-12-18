<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import WorkspaceAvatar from '../display/WorkspaceAvatar.svelte'
  import { radiogroup } from '$lib/ui/radiogroup'
  import { PERSONAS, personaFor } from '$lib/workspaces/persona'
  import { avatars } from '$lib/workspaces/avatar.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'

  // The character that stands for a workspace in the sidebar and in the lists of workspaces. Left alone it is picked from the workspace's folder name, so
  // the first choice is "Automatic", which keeps that and names the character it gives. Opened from the sidebar's workspace menu and from the Workspaces
  // dialog. Choosing saves at once and closes: there is nothing else in it to fill in.
  // Before: the character could not be chosen, only the one the folder name hashed to.
  let busy = $state(false)

  const ask = $derived(ui.persona)
  const automatic = $derived(ask ? personaFor(ask.seed) : undefined)
  const close = () => (ui.persona = null)

  async function choose(avatar: string) {
    if (!ask || busy) return
    if (avatar === ask.avatar) return close()
    busy = true
    try {
      await avatars.choose(ask.name, avatar)
      close()
    } catch (e) {
      ui.toast(errorText(e), 'error')
    } finally {
      busy = false
    }
  }
</script>

{#if ask && automatic}
  <Modal title="Choose a character" label="Character of {ask.display}" width={520} layer="above" onclose={close}>
    <p class="note">The character stands for <strong>{ask.display}</strong> in the sidebar and in the list of workspaces. It is kept in the workspace's own file.</p>
    <!-- Radios, so the arrow keys and a screen reader work as they do for any choice of one; the picture is the label. -->
    <fieldset class="grid" disabled={busy}>
      <legend class="sr">Character</legend>
      <label class="cell" class:chosen={!ask.avatar} title="Picked from the workspace's folder name: {automatic.name}">
        <input type="radio" name="character" checked={!ask.avatar} onclick={() => void choose('')} />
        <WorkspaceAvatar seed={ask.seed} size={48} />
        <span>Automatic</span>
      </label>
      {#each PERSONAS as p (p.id)}
        <label class="cell" class:chosen={ask.avatar === p.id}>
          <input type="radio" name="character" checked={ask.avatar === p.id} onclick={() => void choose(p.id)} />
          <WorkspaceAvatar seed={ask.seed} avatar={p.id} size={48} />
          <span>{p.name}</span>
        </label>
      {/each}
    </fieldset>
    {#snippet actions()}
      <Button onclick={close}>Close</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .note { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-3); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(84px, 1fr)); gap: var(--sp-2); margin: 0; padding: 0; border: 0; min-width: 0; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  .cell { position: relative; display: flex; flex-direction: column; align-items: center; gap: var(--sp-1); padding: var(--sp-2) var(--sp-1); border: 2px solid transparent; border-radius: var(--r-md); cursor: pointer; font-size: var(--fs-sm); color: var(--muted); }
  .cell:hover { background: var(--tint-hover); color: var(--text); }
  .cell:has(input:focus-visible) { outline: 2px solid var(--accent); outline-offset: 1px; }
  .cell:has(input:disabled) { opacity: var(--op-disabled); cursor: default; }
  .cell.chosen { border-color: var(--accent); color: var(--text); }
  input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: inherit; }
</style>
