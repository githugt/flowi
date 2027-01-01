<script lang="ts">
  import { folding } from '$lib/ui/motion'
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  // The scenarios of this request's collection: list them, open one to read or edit its file, add
  // one (type it, or paste one brought from elsewhere), delete one. An overlay is a named set of changes
  // laid over a request version when it is sent; this is not the spec overlay of an imported API.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import { overlayDirty } from '$lib/collection/overlaydirty'
  import { ui } from '$lib/app/ui.svelte'
  import { overlayDeleteText } from '$lib/request/pinexample'
  import type { FlowiOverlayInfo, SpecExport } from '$lib/app/types'

  let { node, overlays, current, onclose }: { node: string; overlays: FlowiOverlayInfo[]; current: string; onclose: () => void } = $props()

  let name = $state('')
  let text = $state('')
  let isNew = $state(false)
  let problem = $state('')
  let loaded = $state('')
  let savedText = $state('') // what the editor held when it was read or last saved

  async function open(n: string) {
    exported = null
    problem = ''
    try {
      text = await RequestService.FlowiOverlayText(node, n)
      savedText = text
      name = n
      loaded = n
      isNew = false
    } catch (e) {
      problem = errorText(e)
    }
  }
  async function create() {
    problem = ''
    text = await RequestService.FlowiOverlayText(node, '')
    savedText = text
    name = ''
    loaded = ''
    isNew = true
  }
  async function save() {
    problem = (await RequestService.SaveFlowiOverlayText(node, name, text)) as string
    if (!problem) {
      loaded = name
      savedText = text
      isNew = false
      ui.toast(`Saved the scenario ${name}.`)
    }
  }
  async function remove() {
    let uses: string[] = []
    try {
      uses = ((await RequestService.FlowiOverlayUses(node, name)) as string[] | null) ?? []
    } catch (e) {
      problem = errorText(e)
      return
    }
    ui.confirm('Delete scenario', overlayDeleteText(name, uses), async () => {
      try {
        await RequestService.DeleteFlowiOverlay(node, name)
        name = ''
        text = ''
        loaded = ''
      } catch (e) {
        problem = errorText(e)
      }
    })
  }
  // The overlay as OpenAPI Overlays for the specs this collection keeps, with what they leave out.
  let exported = $state<SpecExport | null>(null)
  async function exportSpec() {
    problem = ''
    try {
      exported = (await RequestService.ExportFlowiOverlay(node, loaded))
    } catch (e) {
      problem = errorText(e)
    }
  }
  async function saveExport(d: SpecExport['documents'][number]) {
    try {
      const file = await RequestService.SaveSpecExport(d.file, d.yaml)
      if (file) ui.toast(`Saved ${file}.`)
    } catch (e) {
      problem = errorText(e)
    }
  }
  const editing = $derived(isNew || loaded !== '')
  const dirty = $derived(overlayDirty(editing, isNew, name, text, savedText))
  // Going to another overlay asks first when the one open has edits that are not saved.
  function leave(go: () => void) {
    if (dirty) ui.confirm('Discard changes?', `${isNew ? 'The new overlay' : loaded} has edits that are not saved.`, go, 'Discard')
    else go()
  }
  const nameProblem = $derived(isNew && name && !/^[A-Za-z0-9_-][A-Za-z0-9._-]*$/.test(name) ? 'Use letters, digits, “.”, “_” and “-”.' : '')

  $effect(() => {
    if (current && !loaded && !isNew) open(current)
  })
</script>

<Modal title="Scenarios" width={760} maxHeight="86vh" {onclose}>
    <p class="muted">A scenario lays changes over a request variant when it is sent: the same request as a VIP customer, a slow one, one with a bad token. Choose one beside the variant picker; <code>flowi send --flowi-overlay</code> does the same.</p>
    <div class="cols">
      <ul class="list" aria-label="Scenarios">
        {#each overlays as o}
          <li>
            <button class:on={loaded === o.name && !isNew} onclick={() => o.name !== loaded && leave(() => open(o.name))} title={o.description}>
              <strong>{o.name}</strong>{#if dirty && loaded === o.name && !isNew}<span class="dirty" title="Not saved"> ●</span>{/if}
              <span class="muted">{o.shared} shared{o.used ? `, ${o.own} for this request` : ''}</span>
            </button>
          </li>
        {/each}
        {#if !overlays.length}<li class="muted none">No scenarios yet. Edit this request, then choose Save as scenario in the Save menu, or add one here.</li>{/if}
        <li><button class="add" class:on={isNew} onclick={() => leave(create)}>+ New scenario</button></li>
      </ul>
      <div class="edit">
        {#if editing}
          {#if isNew}
            <label class="field"><span>Name</span><input bind:value={name} placeholder="vip" aria-label="Scenario name" /></label>
            {#if nameProblem}<p class="err">{nameProblem}</p>{/if}
          {:else}
            <p class="muted"><code>overlays/{loaded}.flowi-overlay.yaml</code></p>
          {/if}
          <textarea spellcheck="false" bind:value={text} aria-label="Scenario file"></textarea>
          <details use:folding class="help">
            <summary>What can a scenario change?</summary>
            <p>Each item is <code>set</code>, <code>remove</code>, <code>add</code> or <code>merge</code> with a path: <code>url</code>, <code>method</code>, <code>name</code>, <code>docs</code>, <code>headers.X-Tier</code>, <code>query.page</code>, <code>variables.who</code>, <code>settings.timeouts.total</code>, <code>body.json</code> (<code>merge</code> patches a JSON object; <code>null</code> removes a key), <code>body.text</code>, <code>assert</code> (<code>add</code> or <code>remove</code> a check), <code>extract.name</code> and <code>hooks.pre</code>, <code>hooks.post</code> or <code>hooks.message</code> (<code>add</code> or <code>remove</code> a reusable flow, named by its id). Scenarios stack: <code>--flowi-overlay vip+slow</code>, or “+ stack” beside the picker, applies them in order and a later one wins. <code>shared</code> applies to every request that uses the scenario; <code>requests.&lt;id&gt;.ops</code> to one request. <code>was</code> records what the saved variant held, to report drift.</p>
          </details>
          {#if problem}<p class="err">{problem}</p>{/if}
          <div class="actions">
            {#if !isNew}<Button variant="danger" onclick={remove}>Delete</Button>{/if}
            {#if !isNew}<Button title="Write what a spec can hold as an OpenAPI Overlay" onclick={exportSpec}>Export as OpenAPI Overlay…</Button>{/if}
            <span class="grow"></span>
            <Button variant="primary" disabled={!name || !!nameProblem} onclick={save}>Save</Button>
          </div>
          {#if exported}
            <div class="export" role="region" aria-label="OpenAPI Overlay export">
              {#if exported.documents.length === 0}
                <p class="muted">Nothing in this scenario can go into a spec, so no OpenAPI Overlay was made.</p>
              {/if}
              {#each exported.documents as d}
                <p class="muted"><strong>{d.file}</strong> for {d.spec} · {d.requests.length} {d.requests.length === 1 ? 'request' : 'requests'}
                  <Button small onclick={() => saveExport(d)}>Save…</Button></p>
                <textarea readonly spellcheck="false" aria-label={`OpenAPI Overlay for ${d.spec}`}>{d.yaml}</textarea>
              {/each}
              {#if exported.notCarried.length}
                <details use:folding><summary>{exported.notCarried.length} not carried: the spec has no place for it</summary>
                  <ul>{#each exported.notCarried as n}<li>{n}</li>{/each}</ul>
                </details>
              {/if}
            </div>
          {/if}
        {:else}
          <p class="muted">Pick a scenario to read or edit it.</p>
        {/if}
      </div>
    </div>
  {#snippet actions()}<Button onclick={onclose}>Close</Button>{/snippet}
</Modal>

<style>
  p { margin: 0; }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  .dirty { color: var(--warn); }
  .cols { display: flex; gap: var(--sp-3); flex: 1; min-height: 0; }
  .list { list-style: none; margin: 0; padding: 0; width: 210px; flex: none; display: flex; flex-direction: column; gap: var(--sp-0-5); overflow: auto; }
  .list button { width: 100%; display: flex; flex-direction: column; align-items: flex-start; gap: 1px; text-align: left; border: 1px solid transparent; background: transparent; color: var(--text); border-radius: var(--r-md); padding: var(--sp-1-5) var(--sp-2); font: inherit; }
  .list button:hover { background: var(--tint-hover); }
  .list button.on { background: var(--tint-sel); border-color: var(--accent); }
  .list .add { color: var(--accent); }
  .none { padding: var(--sp-1-5) var(--sp-2); }
  .edit { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  textarea { flex: 1; min-height: 180px; resize: none; padding: var(--sp-2); font: var(--fs-sm)/1.5 var(--mono); }
  .field { display: flex; align-items: center; gap: var(--sp-2); }
  .field span { color: var(--muted); font-size: var(--fs-sm); width: 44px; }
  .field input { flex: 1; }
  .export { border-top: 1px solid var(--line); padding-top: var(--sp-2); display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .export textarea { min-height: 90px; flex: none; }
  .export ul { margin: var(--sp-1) 0 0; padding-left: calc(var(--sp-4) + var(--sp-0-5)); font-size: var(--fs-sm); color: var(--muted); }
  .help { font-size: var(--fs-sm); color: var(--muted); }
  .help p { margin-top: var(--sp-1); line-height: 1.5; }
  code { font-size: var(--fs-sm); }
  .actions { display: flex; gap: var(--sp-2); align-items: center; }
  .grow { flex: 1; }
  .err { color: var(--fail-text); font-size: var(--fs-sm); }
  button { background: var(--raised); color: var(--text); border: 0; box-shadow: inset 0 0 0 1px var(--line); border-radius: var(--r-md); padding: 0 var(--sp-3); min-height: var(--ctl-h); font: inherit; font-weight: var(--fw-strong); }
  button:hover:not(:disabled) { background: var(--raised-3); }
  button:disabled { opacity: var(--op-disabled); }
</style>
