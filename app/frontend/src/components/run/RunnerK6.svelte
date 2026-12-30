<script lang="ts">
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Modal from '../ui/Modal.svelte'
  import { RunnerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { RunnerK6 } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
  import { errorText } from '$lib/app/errors'
  // The ticked steps as a k6 script, written by Go (RunnerService.K6). Nothing is sent. What a script cannot say is
  // listed rather than left out quietly.

  let { k6, onclose }: { k6: RunnerK6; onclose: () => void } = $props()
  let said = $state('')
  let error = $state('')

  async function save() {
    error = ''
    try {
      const path = await RunnerService.SaveK6(k6.file, k6.script)
      if (path) said = `Saved to ${path}`
    } catch (e) {
      error = errorText(e)
    }
  }
</script>

<Modal title="k6 script" width={760} scroll {onclose}>
  {#if k6.envVars?.length}<p>Give k6 these with <code>-e</code>: {#each k6.envVars as v, i (v)}{i ? ', ' : ''}<code>{v}</code>{/each}.</p>{/if}
  {#if k6.unsupported?.length}
    <div class="warn" role="note">
      <b>The script does not say:</b>
      <ul>{#each k6.unsupported as line, i (i)}<li>{line}</li>{/each}</ul>
    </div>
  {/if}
  <pre>{k6.script}</pre>
  {#if said}<p role="status">{said}</p>{/if}
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
  {#snippet actions()}
    <Button type="button" variant="ghost" onclick={onclose}>Close</Button>
    <CopyButton text={k6.script} what="the k6 script" />
    <Button type="button" variant="primary" onclick={save}>Save…</Button>
  {/snippet}
</Modal>

<style>
  p { margin: 0 0 var(--sp-2); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .warn { margin-bottom: var(--sp-2); padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--warn-t); font-size: var(--fs-sm); }
  ul { margin: var(--sp-1) 0 0; padding-left: var(--sp-4); }
  pre { margin: 0; padding: var(--sp-2); background: var(--panel); border-radius: var(--r-md); font: var(--fs-sm) var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; }
  .bad { color: var(--fail-text); }
</style>
