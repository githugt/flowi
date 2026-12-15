<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import PathField from '../ui/PathField.svelte'
  import Button from '../ui/Button.svelte'
  import { ManagerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { reported } from '$lib/app/reported'

  // New collection, from anywhere: the sidebar's +, the menus and the Collections screen all set ui.newCollection. Before:
  // the dialog lived inside the Collections screen, so every other way in had to open that screen first.
  let name = $state('')
  let location = $state('')
  let busy = $state(false)

  function close() {
    ui.newCollection = false
  }
  async function create() {
    busy = true
    try {
      if (await reported(ManagerService.NewCollection(name, location), ui.toast, 'Created')) {
        name = location = ''
        close()
      }
    } finally {
      busy = false
    }
  }
</script>

{#if ui.newCollection}
  <Modal title="New collection" width={460} onclose={close}>
    <label class="f"><span>Name</span><TextInput bind:value={name} label="Name" onenter={() => void create()} /></label>
    <PathField bind:value={location} label="Folder (empty: Flowi’s own folder)" />
    {#snippet actions()}
      <Button variant="ghost" onclick={close}>Cancel</Button>
      <Button variant="primary" disabled={!name || busy} onclick={() => void create()}>Create</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .f { display: flex; flex-direction: column; gap: var(--sp-1); color: var(--muted); font-size: var(--fs-sm); margin-bottom: var(--sp-2); }
</style>
