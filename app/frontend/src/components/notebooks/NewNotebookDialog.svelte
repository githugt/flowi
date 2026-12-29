<script lang="ts">
  // New notebook, from anywhere: the sidebar's +, the collection page and the menus set ui.newNotebook. It starts a page
  // for the person who does not know the block format: pick how it starts, pick the requests or flows it runs, and Go
  // writes the page, with a block for each named for what it runs and filled in with what it needs. Nothing runs.
  // Before: a new notebook was an empty file, and every block, its name and its values were typed by hand.
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'
  import { NotebooksService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { notebooks } from '$lib/notebooks/notebooks.svelte'
  import { nameFromTitle, notebookNode, validNotebookName } from '$lib/notebooks/notebooks'
  import { targetKey, toggled } from '$lib/notebooks/targets'
  import Button from '../ui/Button.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import Field from '../ui/Field.svelte'
  import Modal from '../ui/Modal.svelte'
  import RadioGroup from '../ui/RadioGroup.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import TargetPicker from './TargetPicker.svelte'

  let scope = $state('')
  let title = $state('')
  let fileName = $state('')
  let named = $state(false) // the person typed the file name: it stops following the title
  let style = $state('steps')
  let picked = $state<string[]>([])
  let busy = $state(false)
  let error = $state('')

  const ask = $derived(ui.newNotebook)
  $effect(() => {
    if (!ask) return
    notebooks.start()
    scope = ask.scope || app.activeCollection || ''
  })
  const scopes = $derived(notebooks.view.scopes)
  const into = $derived(scopes.find((s) => s.scope === scope) ?? scopes[0])
  const styles = $derived(notebooks.view.styles)
  const current = $derived(styles.find((s) => s.style === style))
  const targets = $derived(into?.targets ?? [])
  const nameOk = $derived(validNotebookName(fileName))
  const taken = $derived(!busy && !!into?.notebooks.some((n) => n.name === fileName))
  const needsSteps = $derived(current?.steps !== 'none')
  const stepsOk = $derived(current?.steps === 'none' || picked.length > 0)

  function typeTitle(t: string) {
    title = t
    if (!named) fileName = nameFromTitle(t)
  }
  function pickStyle(s: string) {
    style = s
    if (s === 'howto' && picked.length > 1) picked = picked.slice(0, 1)
  }
  function close() {
    ui.newNotebook = null
    title = fileName = error = ''
    named = false
    picked = []
    style = 'steps'
  }
  async function create() {
    if (!into || busy) return
    busy = true
    error = ''
    try {
      const steps = picked.map((k) => {
        const t = targets.find((x) => targetKey(x) === k)!
        return { kind: t.kind, target: t.path }
      })
      const made = await NotebooksService.New(into.scope, fileName, title || fileName, style, steps)
      const label = title || fileName
      close()
      app.openScreen(notebookNode(into.scope, made), label)
    } catch (e) {
      error = errorText(e)
    } finally {
      busy = false
    }
  }
</script>

{#if ask}
  <Modal title="New notebook" width={560} scroll onclose={close} onsubmit={() => void create()}>
    <div class="form">
      {#if scopes.length > 1}
        <Field label="In collection"><Dropdown title="Collection" options={scopes.map((s) => ({ value: s.scope, label: s.label }))} value={into?.scope ?? ''} onpick={(v) => ((scope = v), (picked = []))} /></Field>
      {/if}
      <Field label="Title"><TextInput label="Title" placeholder="Place your first order" value={title} ontext={typeTitle} /></Field>
      <Field label="File name (a / makes a folder)"><TextInput mono label="File name" placeholder="guides/place-your-first-order" invalid={!!fileName && (!nameOk || taken)} value={fileName} ontext={(t) => ((fileName = t), (named = true))} /></Field>
      {#if fileName && !nameOk}<p class="bad" role="alert">Use letters, digits, dots, dashes, underscores and spaces, starting with a letter or digit. A / puts the notebook in a folder.</p>{/if}
      {#if taken}<p class="bad" role="alert">This collection already has a notebook called {fileName}.</p>{/if}
      <RadioGroup legend="How should it start?" options={styles.map((s) => ({ value: s.style, label: s.label, hint: s.hint }))} value={style} onchange={pickStyle} />
      {#if current}<p class="muted hint">{current.hint}</p>{/if}
      {#if needsSteps}
        <div class="steps">
          <div class="cap">{current?.steps === 'one' ? 'Which request or flow?' : 'Which requests and flows, in order?'}</div>
          <TargetPicker {targets} picked={picked} onpick={(t) => (picked = toggled(picked, targetKey(t), current?.steps === 'many'))} label="Pick what the notebook runs" />
        </div>
      {/if}
      {#if error}<p class="bad" role="alert">{error}</p>{/if}
    </div>
    {#snippet actions()}
      <Button variant="ghost" onclick={close}>Cancel</Button>
      <Button variant="primary" loading={busy} disabled={!into || !nameOk || taken || !stepsOk} onclick={() => void create()}>Create</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .form { display: flex; flex-direction: column; gap: var(--sp-2-5); }
  .muted { color: var(--muted); }
  .hint { margin: calc(var(--sp-1) * -1) 0 0; font-size: var(--fs-sm); }
  .bad { margin: 0; color: var(--fail-text); font-size: var(--fs-sm); }
  .cap { color: var(--muted); font-size: var(--fs-sm); margin-bottom: var(--sp-1); }
</style>
