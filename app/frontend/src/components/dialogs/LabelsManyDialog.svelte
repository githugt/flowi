<script lang="ts">
  import { WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'
  import { plural } from '$lib/format/plural'
  import { cleanTags, statusWords } from '$lib/tree/devstatus'
  import { applyLabelChange, changes, type LabelChange } from '$lib/tree/labelsmany'
  import type { LabelsView } from '$lib/app/types'
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import Field from '../ui/Field.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'

  // Tags and status for the marked rows: add a tag to all of them, take one off, or give them one status. Each row's own
  // file is written, as the single-row dialog does; a file with comments is asked about first.
  const nodes = $derived(ui.labellingMany)
  let add = $state('')
  let remove = $state('')
  let status = $state('keep') // 'keep' leaves each row's own
  let statuses = $state<string[]>([])
  let busy = $state(false)
  let error = $state('')

  $effect(() => {
    if (!nodes?.length) return
    add = remove = error = ''
    status = 'keep'
    WorkspaceService.Labels(nodes[0]).then((v) => (statuses = (v).statuses.map((s) => s.name)), () => (statuses = []))
  })

  const change = $derived<LabelChange>({ add: cleanTags(add.split(',')), remove: cleanTags(remove.split(',')), status: status === 'keep' ? undefined : status === 'none' ? '' : status })
  const close = () => (ui.labellingMany = null)

  async function apply(drop = false) {
    if (!nodes) return
    busy = true
    error = ''
    try {
      for (const node of nodes) {
        const own = (await WorkspaceService.Labels(node))
        const next = applyLabelChange({ tags: own.tags, status: own.status }, change)
        if (next.tags.join() === own.tags.join() && next.status === own.status) continue
        if (await WorkspaceService.SetLabels(node, next.tags, next.status, drop)) {
          busy = false
          ui.confirm('Rewrite the files?', `${app.find(node)?.label ?? 'A file'} has comments. Saving rewrites it in Flowi’s own layout and drops them.`, () => void apply(true), 'Save anyway')
          return
        }
      }
      close()
    } catch (e) {
      error = errorText(e)
    } finally {
      busy = false
    }
  }
</script>

{#if nodes}
  <Modal title={`Tags and status for ${plural(nodes.length, 'row')}`} width={460} onclose={close}>
    <Field label="Add these tags (separated by commas)">
      <TextInput bind:value={add} label="Tags to add" placeholder="smoke, billing" />
    </Field>
    <Field label="Take these tags off">
      <TextInput bind:value={remove} label="Tags to remove" placeholder="old" />
    </Field>
    <Field label="Status">
      <Select label="Status for all" value={status} onchange={(e) => (status = e.currentTarget.value)}>
        <option value="keep">Leave each as it is</option>
        <option value="none">None</option>
        {#each statuses as s (s)}<option value={s}>{statusWords(s)}</option>{/each}
      </Select>
    </Field>
    {#if error}<p class="err" role="alert">{error}</p>{/if}
    {#snippet actions()}
      <Button variant="ghost" onclick={close}>Cancel</Button>
      <Button variant="primary" disabled={busy || !changes(change)} onclick={() => void apply()}>Apply</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .err { color: var(--fail-text); margin: var(--sp-2) 0 0; }
</style>
