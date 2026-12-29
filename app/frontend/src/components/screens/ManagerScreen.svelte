<script lang="ts">
  import { folding } from '$lib/ui/motion'
  import Mark from '../display/Mark.svelte'
  import ScreenPage from '../display/ScreenPage.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { onDestroy, onMount } from 'svelte'
  import { debounced, type Debounced } from '$lib/app/debounce'
  import { live } from '$lib/app/live'
  import { GitService, ManagerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { pageNode } from '$lib/collection/collectionpage'
  import type { KeptSpec, ManagerView } from '$lib/app/types'
  import PathField from '../ui/PathField.svelte'
  import SpecUpdateDialog from '../dialogs/SpecUpdateDialog.svelte'
  import KVRows from '../request/KVRows.svelte'
  import { errorText } from '$lib/app/errors'
  import { app } from '$lib/app/app.svelte'
  import { reported } from '$lib/app/reported'
  import { tryExample } from '$lib/home/example'
  import Modal from '../ui/Modal.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import { dependentsOf, tabsIn, unmountNote } from '$lib/app/unmount'
  import { collectionRoot } from '$lib/tree/treewalk'
  import Hint from '../display/Hint.svelte'
  import Button from '../ui/Button.svelte'
  import { glossary } from '$lib/home/glossary'
  import type { KV } from '$lib/app/types'

  let view = $state<ManagerView>({ collections: [] })
  let mountDir = $state('')
  let bundleFile = $state('')
  let arazzoRef = $state('')
  let relocate = $state<Record<string, string>>({})
  // Each action keeps what was typed until it worked, and says why when it did not. Before: the fields cleared at
  // once, and a refusal was an error line at the top of the page, far from the form.
  let busy = $state('')
  async function attempt(kind: string, call: Promise<unknown>, ok: string, clear: () => void) {
    busy = kind
    try {
      if (await reported(call, ui.toast, ok)) clear()
    } finally {
      busy = ''
    }
  }
  async function openTheExample() {
    busy = 'example'
    try {
      await tryExample()
    } finally {
      busy = ''
    }
  }
  let draftDir = $state<Record<string, string>>({})
  // A collection's path field starts empty: binding the missing entry (undefined) to PathField, whose
  // value has a default, threw (props_invalid_value) and the screen showed no collections at all.

  onMount(() => live<ManagerView>('manager', () => ManagerService.State(), (v) => (view = v)))

  // The variables of each collection: read in templates as {{collection_var.name}}; the selected
  // environment overrides one of the same name.
  let variables = $state<Record<string, KV[]>>({})
  let variableError = $state<Record<string, string>>({})
  $effect(() => {
    for (const c of view.collections) {
      if (c.missing || variables[c.id]) continue
      ManagerService.Variables(c.id)
        .then((rows) => (variables[c.id] = rows))
        .catch(() => (variables[c.id] = []))
    }
  })
  async function saveVariables(id: string, rows: KV[], drop = false) {
    variableError[id] = ''
    try {
      const needsConfirm = await ManagerService.SetVariables(id, rows.filter((r) => r.Key), drop)
      if (needsConfirm) {
        ui.confirm('Comments will be lost', 'The collection file has comments; saving rewrites it without them. Save anyway?', () => saveVariables(id, rows, true), 'Save')
        return
      }
      variables[id] = rows
    } catch (e) {
      variableError[id] = errorText(e)
    }
  }

  async function addIgnore(id: string) {
    try {
      ui.toast(await GitService.AddToGitignore(id))
      advice[id] = (await ManagerService.RepoAdvice(id)) ?? []
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  // What to do about the generated files of a collection in a git repository, read once per collection.
  let advice = $state<Record<string, string[]>>({})
  $effect(() => {
    for (const c of view.collections) {
      if (c.missing || c.draft || advice[c.id]) continue
      advice[c.id] = [] // set first, so the effect does not ask again while the answer is on its way
      ManagerService.RepoAdvice(c.id).then((a) => (advice[c.id] = a)).catch(() => (advice[c.id] = []))
    }
  })

  // A save follows a pause in typing, not each keystroke: one per collection, flushed when the screen closes.
  const saves: Record<string, Debounced<[KV[]]>> = {}
  function saveLater(id: string, rows: KV[]) {
    variables[id] = rows // what is typed stays on screen while the save waits
    ;(saves[id] ??= debounced((r: KV[]) => saveVariables(id, r), 700))(rows)
  }
  onDestroy(() => Object.values(saves).forEach((d) => d.flush()))

  // The question names what runs the draft's requests and flows from other collections, as the tree's Delete does.
  // Before: the same fixed question for every collection, whatever used it.
  async function discard(id: string) {
    const q = (await ManagerService.DiscardQuestion(id))
    ui.confirm(q.title || 'Delete collection', q.text, () => ManagerService.Discard(id), q.action || 'Delete')
  }

  // The specs each collection keeps (imported OpenAPI documents), for Update from spec.
  let specs = $state<Record<string, KeptSpec[]>>({})
  let updating = $state<{ collection: string; spec: KeptSpec } | null>(null)
  let comparing = $state<{ collection: string; spec: KeptSpec } | null>(null)
  $effect(() => {
    for (const c of view.collections) {
      if (c.missing) continue
      ManagerService.KeptSpecs(c.id)
        .then((k) => (specs[c.id] = k))
        .catch(() => (specs[c.id] = [])) // a folder that cannot be read offers no update
    }
  })
</script>

{#if updating}<SpecUpdateDialog collection={updating.collection} spec={updating.spec} onclose={() => (updating = null)} />{/if}
{#if comparing}<SpecUpdateDialog mode="check" collection={comparing.collection} spec={comparing.spec} onclose={() => (comparing = null)} />{/if}
<ScreenPage>
  {#if view.error}<p class="err">{view.error}</p>{/if}
  <h3>Collections <Button small onclick={() => (ui.newCollection = true)}>New collection…</Button></h3>
  {#if view.collections.length === 0}
    <EmptyState icon="folder" title="No collections yet" hint="Try the example, make a collection, or mount a folder that has a flowi.yaml.">
      <Button variant="primary" loading={busy === 'example'} onclick={openTheExample}>Try the example</Button>
      <Button onclick={() => (ui.newCollection = true)}>New collection…</Button>
    </EmptyState>
  {/if}
  {#each view.collections as c (c.id)}
    <div class="card">
      <div class="top">
        <strong>{c.name || c.id}</strong>
        {#if c.missing}<span class="tag bad">missing</span>{/if}
        {#if c.draft}<span class="tag">draft</span>{/if}
        <span class="spacer"></span>
        {#if !c.draft && !c.missing}<Button onclick={() => app.openScreen(pageNode(c.id), c.name || c.id)}>Overview</Button>{/if}
        {#if c.draft}
          <Button onclick={() => discard(c.id)}>Delete…</Button>
        {:else}
          <Button onclick={() => ui.confirm(`Unmount ${c.name || c.id}?`, unmountNote(c.name || c.id, tabsIn(collectionRoot(app.tree?.roots, c.id), app.tabs), dependentsOf(c.name, view.collections)), () => ManagerService.Unmount(c.id), 'Unmount')}>Unmount…</Button>
        {/if}
      </div>
      <code class="path">{c.path || '(kept in Flowi’s own folder)'}</code>
      {#each specs[c.id] ?? [] as k (k.name)}
        <div class="line spec">
          <span>Spec <code>{k.spec}</code>{#if k.overlays.length}<span class="muted">{` · OpenAPI Overlays: ${k.overlays.join(', ')}`}</span>{/if}</span>
          <span class="spacer"></span>
          <Button title="Compare a newer version of this document with the kept copy: what changed, what breaks and what it reaches. Nothing is written" onclick={() => (comparing = { collection: c.id, spec: k })}>Check for changes…</Button>
          <Button onclick={() => (updating = { collection: c.id, spec: k })}>Update from spec…</Button>
        </div>
      {/each}
      {#if !c.missing}
        <details use:folding class="vars">
          <summary>Variables {#if (variables[c.id] ?? []).length}<span class="muted">({variables[c.id].length})</span>{/if}</summary>
          <p class="muted">Values every request and flow of this collection can read as <code>{'{{collection_var.name}}'}</code>. An environment variable of the same name overrides one.</p>
          <KVRows rows={variables[c.id] ?? []} keyLabel="name" onchange={(rows) => saveLater(c.id, rows)}
            empty={{ icon: 'list', title: 'No collection variables', hint: 'A base URL or a region that belongs to this collection, not to an environment.', add: 'Add variable' }} />
          {#if variableError[c.id]}<p class="err">{variableError[c.id]}</p>{/if}
        </details>
      {/if}
      {#if advice[c.id]?.length}
        <div class="advice" role="note">
          <strong>Keep your repo clean</strong>
          {#each advice[c.id] as a}<p>{a}{#if a.includes('*.examples/')}{' '}<Button small onclick={() => addIgnore(c.id)}>Add to .gitignore</Button>{/if}</p>{/each}
        </div>
      {/if}
      {#each c.deps as d}
        <div class="dep"><span class:ok={d.mounted} class:bad={!d.mounted}><Mark g={d.mounted ? '✓' : '✗'} /></span> depends on {d.name} <span class="muted">{d.repo}</span></div>
      {/each}
      {#if c.missing}
        <div class="line">
          <PathField bind:value={() => relocate[c.id] ?? '', (v) => (relocate[c.id] = v)} label="New location" />
          <Button disabled={!relocate[c.id] || busy === 'relocate'} onclick={() => attempt('relocate', ManagerService.Relocate(c.id, relocate[c.id]), 'Relocated', () => delete relocate[c.id])}>Relocate</Button>
        </div>
      {/if}
      {#if c.draft}
        <div class="line">
          <PathField bind:value={() => draftDir[c.id] ?? '', (v) => (draftDir[c.id] = v)} label="Move it into this empty folder" />
          <Button disabled={!draftDir[c.id] || busy === 'save'} onclick={() => attempt('save', ManagerService.SaveDraft(c.id, draftDir[c.id]), 'Saved', () => delete draftDir[c.id])}>Save here</Button>
        </div>
      {/if}
    </div>
  {/each}

  <h3>Try the example</h3>
  <p class="muted">A small collection with a demo server of its own, started inside Flowi on a free port and gone when you quit. It opens with the <b>demo</b> environment chosen, so its flows (log in, create a user, check it) run at once with nothing to set up.</p>
  <div class="line"><Button variant="primary" loading={busy === 'example'} onclick={openTheExample}>Open the example</Button></div>

  <h3>Mount an existing collection</h3>
  <div class="line">
    <PathField bind:value={mountDir} label="Folder with a flowi.yaml" />
    <Button disabled={!mountDir || busy === 'mount'} onclick={() => attempt('mount', ManagerService.Mount(mountDir), 'Mounted', () => (mountDir = ''))}>Mount</Button>
  </div>

  <h3>Open an Arazzo document<Hint>{glossary.arazzo}</Hint></h3>
  <p class="muted">An Arazzo file (or an address) with the OpenAPI description it names. It opens as a collection of its workflows, made in memory and gone when you quit; nothing is mounted or written. Press Run on a flow with <b>No environment</b> chosen to use the server the description names, or choose an environment that has a <code>base_url</code>.</p>
  <div class="line">
    <PathField bind:value={arazzoRef} label="An .arazzo.yaml file or an https:// address" kind="file" />
    <Button disabled={!arazzoRef || busy === 'arazzo'} onclick={() => attempt('arazzo', ManagerService.OpenArazzo(arazzoRef), 'Opened', () => (arazzoRef = ''))}>Open</Button>
  </div>

  <h3>Open a run bundle</h3>
  <p class="muted">A .flowi-run file is one run of a flow: the steps, the seed, the inputs and every call. It opens as a collection; press Run on its flow to see the run again, without sending anything.</p>
  <div class="line">
    <PathField bind:value={bundleFile} label="A .flowi-run file" kind="file" />
    <Button disabled={!bundleFile || busy === 'bundle'} onclick={() => attempt('bundle', ManagerService.OpenBundle(bundleFile), 'Opened', () => (bundleFile = ''))}>Open</Button>
  </div>

</ScreenPage>
<style>
  .advice { margin: var(--sp-1-5) 0; padding: var(--sp-2) var(--sp-3); border: 1px solid var(--line); border-left: 3px solid var(--warn); border-radius: var(--r-md); background: var(--warn-t); font-size: var(--fs-sm); }
  .advice p { margin: var(--sp-1) 0 0; }
  h3 { margin: var(--sp-6) 0 var(--sp-2); font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  h3:first-of-type { margin-top: 0; }
  .card { border: 1px solid var(--line); border-radius: var(--r-xl); background: var(--panel); padding: var(--sp-2-5) var(--sp-3); margin: var(--sp-2) 0; display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .top { display: flex; align-items: center; gap: var(--sp-2); }
  .path { color: var(--muted); font: var(--fs-sm) var(--mono); }
  .tag { font-size: var(--fs-sm); border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-2); color: var(--muted); }
  .tag.bad, .bad { color: var(--fail-text); }
  .ok { color: var(--ok); }
  .dep { font-size: var(--fs-sm); }
  .vars summary { cursor: default; font-size: var(--fs-sm); }
  .vars p { margin: var(--sp-1) 0; font-size: var(--fs-sm); }
  .line { display: flex; gap: var(--sp-2); align-items: flex-end; }
  .line :global(.f) { flex: 1; }
  .line.spec { align-items: center; font-size: var(--fs-sm); }
  .line.spec code { font-size: var(--fs-sm); }
</style>
