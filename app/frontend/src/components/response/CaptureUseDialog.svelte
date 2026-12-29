<script lang="ts">
  // Use a saved recording as the data of a request. A saved capture file is a CSV inside the collection, which is what a
  // data file request reads: this chooses which data file request reads it, an existing one or a new one named here, and
  // opens it. Go saved the recording first and does the pointing; the request shows the change like any other edit, to
  // save with the others.
  // Before: a recording could be saved and sent on, but not offered as the data of a request.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import Button from '../ui/Button.svelte'
  import Field from '../ui/Field.svelte'
  import Modal from '../ui/Modal.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import type { CaptureData } from '$lib/app/types'

  let { node, data }: { node: string; data: CaptureData } = $props()

  // The empty path is "a new data file query".
  let request = $state('')
  // The name is the suggestion until the person types another.
  let typed = $state<string | null>(null)
  const name = $derived(typed ?? data.name)
  let busy = $state(false)

  async function use() {
    busy = true
    try {
      await RequestService.CaptureUseData(node, request, request ? '' : name)
    } catch (e) {
      ui.fail(e)
    } finally {
      busy = false
    }
  }
  // Closing leaves the saved file where it is; Go closes the choice, and with it this dialog, after the request is opened.
  function close() {
    void RequestService.CaptureCloseData(node).catch(ui.fail)
  }
</script>

<Modal title="Use as data" width={560} onclose={close} onsubmit={(e) => { e.preventDefault(); void use() }}>
  <p class="sub">The messages are saved in <code>{data.file}</code>. A data file request reads a file like that as a table, one row for each message; choose the request that reads it.</p>
  <Field label="Request that reads it">
    <Select fill value={request} onchange={(e) => (request = e.currentTarget.value)} disabled={busy}>
      <option value="">A new data file query</option>
      {#each data.requests as r (r.path)}<option value={r.path}>{r.name}</option>{/each}
    </Select>
  </Field>
  {#if request}
    <p class="muted note">The request is opened with its file set to <code>{data.file}</code>, as a change to save with the others. Its query is left as it is.</p>
  {:else}
    <Field label="Name of the new request"><TextInput mono label="Name of the new request" value={name} ontext={(t) => (typed = t)} disabled={busy} /></Field>
    <p class="muted note">Its query looks at the first table of the file. The columns are <code>seq</code>, <code>at</code>, <code>type</code>, <code>key</code>, <code>partition</code>, <code>offset</code>, <code>headers</code> and <code>body</code>.</p>
  {/if}
  {#snippet actions()}
    <span class="grow"></span>
    <Button variant="ghost" onclick={close}>Cancel</Button>
    <Button variant="primary" type="submit" loading={busy}>Use as data</Button>
  {/snippet}
</Modal>

<style>
  .sub, .note { margin: 0; font-size: var(--fs-sm); }
  .muted { color: var(--muted); }
  .grow { flex: 1; }
  code { font-family: var(--mono); }
</style>
