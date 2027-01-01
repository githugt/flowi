<script lang="ts">
  // The recorded messages as a list that can be changed before they are sent: untick or delete a message, change one in
  // place, or add messages of your own (to try an odd case). Edited and added rows are marked. The list lives in Go (it
  // is the recording), so closing this window loses nothing; Save writes the ticked messages as a file of the collection.
  // Before: what a live feed showed could be copied out, but not kept, corrected and sent on.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import AreaField from '../ui/AreaField.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Modal from '../ui/Modal.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'
  import { oneLine, recordingSummary } from '$lib/response/capture'
  import type { CaptureView } from '$lib/app/types'

  let { node, capture, onclose, onsend }: { node: string; capture: CaptureView; onclose: () => void; onsend: () => void } = $props()

  // The row whose text is open for editing, and the row the next added message goes after.
  let editing = $state<number | null>(null)
  let draft = $state('')
  let problem = $state('')
  let typed = $state<string | null>(null)
  const file = $derived(typed ?? (capture.file || capture.suggestedFile))
  const after = $derived(capture.messages.find((m) => m.id === editing))

  async function run(call: () => Promise<unknown>) {
    problem = ''
    try {
      await call()
    } catch (e) {
      problem = errorText(e)
    }
  }
  async function add(at: number) {
    await run(async () => {
      await RequestService.CaptureAdd(node, at, draft)
      draft = ''
    })
  }
  const save = () => run(() => RequestService.CaptureSave(node, file))
  async function remove(id: number) {
    if (editing === id) editing = null
    await RequestService.CaptureRemove(node, id).catch(ui.fail)
  }
</script>

<Modal title="Edit messages" width={820} scroll onclose={onclose}>
  <p class="muted sub">{recordingSummary(capture)}</p>
  <table>
    <thead>
      <tr><th scope="col"><span class="sr-only">Send</span></th><th scope="col">#</th><th scope="col">Message <span class="soft">(sent exactly as written)</span></th><th scope="col"><span class="sr-only">Actions</span></th></tr>
    </thead>
    <tbody>
      {#each capture.messages as m (m.id)}
        <tr class:edited={m.origin === 'edited'} class:added={m.origin === 'added'}>
          <td><Checkbox checked={m.include} label={`Send message ${m.number}`} onchange={(on) => RequestService.CaptureInclude(node, m.id, on).catch(ui.fail)} /></td>
          <td class="n">{m.number}</td>
          <td class="msg">
            {#if editing === m.id}
              <AreaField mono rows={4} label={`Message ${m.number}`} value={m.body} oninput={(t) => RequestService.CaptureSetBody(node, m.id, t).catch(ui.fail)} />
            {:else}
              <span class="body">{oneLine(m.body)}</span>
            {/if}
          </td>
          <td class="acts">
            {#if m.binary}<span class="chip" title="The bytes are shown in base64, and sent as bytes">binary</span>{/if}
            {#if m.origin === 'edited'}<span class="chip warn">edited</span>{/if}
            {#if m.origin === 'added'}<span class="chip ok">added by you</span>{/if}
            {#if m.masked}<span class="chip warn" title="The real value was never kept, so this message is not sent until the text is changed">holds a masked secret</span>{/if}
            <Button small variant="ghost" aria-label={`${editing === m.id ? 'Finish editing' : 'Edit'} message ${m.number}`} onclick={() => (editing = editing === m.id ? null : m.id)}>{editing === m.id ? 'Done' : 'Edit'}</Button>
            {#if m.origin === 'edited'}<Button small variant="ghost" aria-label={`Undo the changes to message ${m.number}`} onclick={() => RequestService.CaptureUndo(node, m.id).catch(ui.fail)}>Undo</Button>{/if}
            <Button small variant="ghost" danger aria-label={`Delete message ${m.number}`} onclick={() => remove(m.id)}>Delete</Button>
          </td>
        </tr>
      {:else}
        <tr><td colspan="4" class="muted">No messages. Add one below.</td></tr>
      {/each}
    </tbody>
  </table>
  {#if capture.pages > 1}
    <nav class="pages" aria-label="Pages of messages">
      <Button small variant="ghost" disabled={capture.page === 0} onclick={() => RequestService.CapturePage(node, capture.page - 1).catch(ui.fail)}>Previous</Button>
      <span class="muted">Page {capture.page + 1} of {capture.pages}</span>
      <Button small variant="ghost" disabled={capture.page + 1 >= capture.pages} onclick={() => RequestService.CapturePage(node, capture.page + 1).catch(ui.fail)}>Next</Button>
    </nav>
  {/if}
  <div class="add">
    <AreaField mono rows={2} label="Add your own message" value={draft} oninput={(t) => (draft = t)} placeholder={'{"id": "…"}'} />
    <div class="adds">
      <Button disabled={!draft.trim()} onclick={() => add(0)}>Add at the end</Button>
      {#if after}<Button disabled={!draft.trim()} onclick={() => add(after.id)}>Add after #{after.number}</Button>{/if}
    </div>
  </div>
  <p class="muted note">Unticked messages are not sent or saved. Text such as <code>{'{{vars.x}}'}</code> is sent as typed, not replaced. A message must be valid for the destination's type (JSON for a request that sends JSON); the dry run says if one is not.</p>
  {#if problem || capture.problem}<p class="bad" role="alert">{problem || capture.problem}</p>{/if}
  <div class="foot">
    <span class="save">
      <span class="path"><TextInput mono label="File in the collection" value={file} ontext={(t) => (typed = t)} /></span>
      <Button loading={capture.busy === 'saving'} disabled={!capture.ticked} onclick={save}>Save</Button>
    </span>
    <span class="grow"></span>
    <Button variant="ghost" onclick={onclose}>Close</Button>
    <Button variant="primary" disabled={!capture.ticked} onclick={onsend}>Send these…</Button>
  </div>
  {#if capture.file && !capture.unsaved}<p class="muted note" role="status">Saved to <code>{capture.file}</code>.</p>{/if}
</Modal>

<style>
  .muted { color: var(--muted); }
  .sub { margin: 0; font-size: var(--fs-sm); }
  table { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); }
  th { text-align: left; color: var(--muted); font-weight: var(--fw-strong); padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); }
  .soft { font-weight: normal; }
  td { padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); vertical-align: top; }
  .n { color: var(--muted); width: 36px; font-variant-numeric: tabular-nums; }
  .msg { width: 100%; }
  .body { display: block; max-width: 420px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: var(--fs-sm) var(--mono); }
  .acts { white-space: nowrap; }
  .pages { display: flex; align-items: center; justify-content: center; gap: var(--sp-3); font-size: var(--fs-sm); }
  tr.edited { background: var(--warn-t); }
  tr.added { background: var(--ok-t); }
  .chip { display: inline-block; padding: 0 var(--sp-2); border-radius: var(--r-sm); font-size: var(--fs-sm); }
  .chip.warn { background: var(--warn-t); color: var(--warn); box-shadow: inset 0 0 0 1px var(--warn); }
  .chip.ok { background: var(--ok-t); color: var(--ok-text); }
  .add { display: flex; flex-direction: column; gap: var(--sp-2); }
  .adds { display: flex; gap: var(--sp-2); }
  .note { margin: 0; font-size: var(--fs-sm); }
  .bad { margin: 0; color: var(--fail-text); font-size: var(--fs-sm); }
  .foot { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .save { display: flex; align-items: center; gap: var(--sp-2); }
  .path { width: 280px; }
  .grow { flex: 1; }
  code { font-family: var(--mono); }
</style>
