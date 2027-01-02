<script lang="ts">
  import { coverOf } from '$lib/collection/covers'
  import Mark from '../display/Mark.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import Tile from '../display/Tile.svelte'
  import Pill from '../display/Pill.svelte'
  import Stat from '../display/Stat.svelte'
  import Icon from '../display/Icon.svelte'
  import { onDestroy, onMount } from 'svelte'
  import { debounced, type Debounced } from '$lib/app/debounce'
  import { live } from '$lib/app/live'
  import { GitService, ManagerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { pageNode } from '$lib/collection/collectionpage'
  import type { CollectionHealth, CollectionView, KeptSpec, ManagerView } from '$lib/app/types'
  import PathField from '../ui/PathField.svelte'
  import SpecUpdateDialog from '../dialogs/SpecUpdateDialog.svelte'
  import KVRows from '../request/KVRows.svelte'
  import { errorText } from '$lib/app/errors'
  import { app } from '$lib/app/app.svelte'
  import { reported } from '$lib/app/reported'
  import { tryExample } from '$lib/home/example'
  import EmptyState from '../display/EmptyState.svelte'
  import { dependentsOf, tabsIn, unmountNote } from '$lib/app/unmount'
  import { collectionRoot } from '$lib/tree/treewalk'
  import Button from '../ui/Button.svelte'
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

  // What each card shows beside the name: counts, the latest runs and the standing with the spec. Read after the
  // list, one collection at a time, and again whenever the list changes or an update from a spec closes.
  let health = $state<Record<string, CollectionHealth>>({})
  function readHealth(collections: CollectionView[]) {
    for (const c of collections) {
      if (c.missing) continue
      ManagerService.Health(c.id)
        .then((h) => (health[c.id] = h))
        .catch(() => {}) // a card without figures still opens its collection
    }
  }

  onMount(() =>
    live<ManagerView>('manager', () => ManagerService.State(), (v) => {
      view = v
      readHealth(v.collections)
    }),
  )

  const initials = (name: string) => name.split(/[\s_-]+/).filter(Boolean).slice(0, 2).map((w) => w[0]!.toUpperCase()).join('')
  const STANDING: Record<string, string> = { ok: 'var(--c-green)', changes: 'var(--c-amber)', none: 'var(--muted)', broken: 'var(--fail)' }
  const RUN_WORDS: Record<string, string> = { p: 'passed', f: 'failed' }
  const runsSaid = (runs: string) => {
    const said = [...runs].flatMap((r) => (RUN_WORDS[r] ? [RUN_WORDS[r]] : []))
    return said.length ? `Latest runs, oldest first: ${said.join(', ')}` : 'No runs yet'
  }

  // The card whose details are open, and the draft card asking where to be saved.
  let opened = $state('')
  let saving = $state('')
  // The button and Enter in the path do the same. Before: Enter did nothing.
  function saveDraft(id: string) {
    if (busy !== 'save') attempt('save', ManagerService.SaveDraft(id, draftDir[id]), 'Saved', () => delete draftDir[id])
  }
  // Which way of adding a collection is asking for its path.
  let adding = $state<'' | 'mount' | 'arazzo' | 'bundle'>('')
  const ways = [
    { id: 'new', icon: 'plus', tone: 'var(--accent)', title: 'New collection', sub: 'start empty' },
    { id: 'mount', icon: 'folder', tone: 'var(--c-amber)', title: 'Open a folder', sub: 'with a flowi.yaml' },
    { id: 'arazzo', icon: 'layers', tone: 'var(--c-purple)', title: 'Open an Arazzo file', sub: 'runs in memory, writes nothing' },
    { id: 'example', icon: 'bolt', tone: 'var(--c-green)', title: 'Try the example', sub: 'runs with no setup' },
  ] as const
  function choose(id: (typeof ways)[number]['id']) {
    if (id === 'new') ui.newCollection = true
    else if (id === 'example') void openTheExample()
    else adding = adding === id ? '' : id
  }

  const nameOf = (c: CollectionView) => c.name || c.id
  const askUnmount = (c: CollectionView) =>
    ui.confirm(`Unmount ${nameOf(c)}?`, unmountNote(nameOf(c), tabsIn(collectionRoot(app.tree?.roots, c.id), app.tabs), dependentsOf(c.name, view.collections)), () => ManagerService.Unmount(c.id), 'Unmount')

  function menu(e: MouseEvent, c: CollectionView) {
    const at = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const kept = specs[c.id] ?? []
    const of = (k: KeptSpec) => (kept.length > 1 ? ` (${k.name})` : '')
    ui.openMenu(at.left, at.bottom, [
      { label: opened === c.id ? 'Hide details' : 'Variables and details', run: () => (opened = opened === c.id ? '' : c.id) },
      ...kept.flatMap((k) => [
        { label: `Check for changes…${of(k)}`, run: () => (comparing = { collection: c.id, spec: k }) },
        { label: `Update from spec…${of(k)}`, run: () => (updating = { collection: c.id, spec: k }) },
      ]),
      c.draft ? { label: 'Delete…', run: () => void discard(c.id) } : { label: 'Unmount…', run: () => askUnmount(c) },
    ])
  }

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

{#if updating}<SpecUpdateDialog collection={updating.collection} spec={updating.spec} onclose={() => { updating = null; readHealth(view.collections) }} />{/if}
{#if comparing}<SpecUpdateDialog mode="check" collection={comparing.collection} spec={comparing.spec} onclose={() => (comparing = null)} />{/if}
<ToolPage title="Collections" sub={`${view.collections.length} in this workspace`} tone="var(--c-amber)">
  {#if view.error}<p class="banner bad" role="alert">{view.error}</p>{/if}

  <div class="grid2">
    {#each ways as w (w.id)}
      <button type="button" class="action" style:--c={w.tone} aria-expanded={w.id === 'mount' || w.id === 'arazzo' ? adding === w.id : undefined}
        disabled={w.id === 'example' && busy === 'example'} onclick={() => choose(w.id)}>
        <Tile icon={w.icon} tone={w.tone} size={40} />
        <span><b>{w.title}</b><small>{w.sub}</small></span>
      </button>
    {/each}
  </div>

  {#if adding === 'mount'}
    <div class="card ask">
      <PathField bind:value={mountDir} label="Folder with a flowi.yaml" />
      <Button variant="primary" disabled={!mountDir || busy === 'mount'} onclick={() => attempt('mount', ManagerService.Mount(mountDir), 'Mounted', () => (mountDir = ''))}>Mount</Button>
    </div>
  {:else if adding === 'arazzo'}
    <div class="card">
      <p class="muted">An Arazzo file (or an address) with the OpenAPI description it names. It opens as a collection of its workflows, made in memory and gone when you quit; nothing is mounted or written. Press Run on a flow with <b>No environment</b> chosen to use the server the description names, or choose an environment that has a <code>base_url</code>.</p>
      <div class="ask">
        <PathField bind:value={arazzoRef} label="An .arazzo.yaml file or an https:// address" kind="file" />
        <Button variant="primary" disabled={!arazzoRef || busy === 'arazzo'} onclick={() => attempt('arazzo', ManagerService.OpenArazzo(arazzoRef), 'Opened', () => (arazzoRef = ''))}>Open</Button>
      </div>
    </div>
  {:else if adding === 'bundle'}
    <div class="card">
      <p class="muted">A .flowi-run file is one run of a flow: the steps, the seed, the inputs and every call. It opens as a collection; press Run on its flow to see the run again, without sending anything.</p>
      <div class="ask">
        <PathField bind:value={bundleFile} label="A .flowi-run file" kind="file" />
        <Button variant="primary" disabled={!bundleFile || busy === 'bundle'} onclick={() => attempt('bundle', ManagerService.OpenBundle(bundleFile), 'Opened', () => (bundleFile = ''))}>Open</Button>
      </div>
    </div>
  {/if}

  {#if view.collections.length === 0}
    <EmptyState icon="folder" title="No collections yet" hint="Try the example, make a collection, or mount a folder that has a flowi.yaml.">
      <Button variant="primary" loading={busy === 'example'} onclick={openTheExample}>Try the example</Button>
      <Button onclick={() => (ui.newCollection = true)}>New collection…</Button>
    </EmptyState>
  {/if}

  <div class="grid2">
    {#each view.collections as c (c.id)}
      {@const h = health[c.id]}
      {@const unmounted = c.deps.filter((d) => !d.mounted).length}
      <div class="card lift cover" class:wide={opened === c.id} style:--c={coverOf(c.id)}>
        <div class="band">
          <span aria-hidden="true">{initials(nameOf(c))}</span>
          <button type="button" class="dots" title="More" aria-label={`More for ${nameOf(c)}`} onclick={(e) => menu(e, c)}><Icon name="more" /></button>
        </div>
        <div class="row"><h3>{nameOf(c)}</h3>{#if c.draft}<Pill>draft</Pill>{/if}{#if c.missing}<Pill tone="var(--fail)">missing</Pill>{/if}</div>
        {#if c.missing}
          <code class="path">{c.path}</code>
          <div class="ask">
            <PathField bind:value={() => relocate[c.id] ?? '', (v) => (relocate[c.id] = v)} label="New location" />
            <Button variant="primary" disabled={!relocate[c.id] || busy === 'relocate'} onclick={() => attempt('relocate', ManagerService.Relocate(c.id, relocate[c.id]), 'Relocated', () => delete relocate[c.id])}>Relocate</Button>
          </div>
          <div class="row end"><Button variant="ghost" onclick={() => askUnmount(c)}>Unmount…</Button></div>
        {:else}
          <div class="row">
            <Stat value={h?.requests ?? '–'} label="requests" />
            <Stat value={h?.flows ?? '–'} label="flows" />
            <span class="grow"></span>
            {#if h}
              <span class="hist" role="img" aria-label={runsSaid(h.runs)} title={runsSaid(h.runs)}>{#each [...h.runs] as r}<i class={r}></i>{/each}</span>
            {/if}
          </div>
          {#if advice[c.id]?.length || unmounted}
            <div class="row wrap">
              {#if unmounted}<Button variant="link" onclick={() => (opened = c.id)}>{unmounted} {unmounted === 1 ? 'dependency' : 'dependencies'} not mounted</Button>{/if}
              {#if advice[c.id]?.length}<Button variant="link" onclick={() => (opened = c.id)}>Keep your repo clean</Button>{/if}
            </div>
          {/if}
          <div class="row between foot">
            {#if h}<Pill tone={STANDING[h.state]} title={h.hint}>{h.text}</Pill>{:else}<span></span>{/if}
            {#if c.draft}
              <Button variant="primary" aria-expanded={saving === c.id} onclick={() => (saving = saving === c.id ? '' : c.id)}>Save to a folder…</Button>
            {:else}
              <Button variant="primary" onclick={() => app.openScreen(pageNode(c.id), nameOf(c))}>Open</Button>
            {/if}
          </div>
          {#if c.draft && saving === c.id}
            <div class="ask">
              <PathField bind:value={() => draftDir[c.id] ?? '', (v) => (draftDir[c.id] = v)} label="Move it into this empty folder" onenter={() => saveDraft(c.id)} />
              <Button disabled={!draftDir[c.id] || busy === 'save'} onclick={() => saveDraft(c.id)}>Save here</Button>
            </div>
          {/if}
          {#if opened === c.id}
            <div class="details">
              <code class="path">{c.path || '(kept in Flowi’s own folder)'}</code>
              {#each specs[c.id] ?? [] as k (k.name)}
                <div class="row wrap">
                  <span class="grow">Spec <code>{k.spec}</code>{#if k.overlays.length}<span class="muted">{` · OpenAPI Overlays: ${k.overlays.join(', ')}`}</span>{/if}</span>
                  <Button title="Compare a newer version of this document with the kept copy: what changed, what breaks and what it reaches. Nothing is written" onclick={() => (comparing = { collection: c.id, spec: k })}>Check for changes…</Button>
                  <Button onclick={() => (updating = { collection: c.id, spec: k })}>Update from spec…</Button>
                </div>
              {/each}
              {#if advice[c.id]?.length}
                <div class="banner warn note" role="note">
                  <strong>Keep your repo clean</strong>
                  {#each advice[c.id] ?? [] as a}<span>{a}{#if a.includes('*.examples/')}{' '}<Button small onclick={() => addIgnore(c.id)}>Add to .gitignore</Button>{/if}</span>{/each}
                </div>
              {/if}
              {#each c.deps as d}
                <div><span class:ok={d.mounted} class:bad={!d.mounted}><Mark g={d.mounted ? '✓' : '✗'} /></span> depends on {d.name} <span class="muted">{d.repo}</span></div>
              {/each}
              <h4>Variables</h4>
              <p class="muted">Values every request and flow of this collection can read as <code>{'{{collection_var.name}}'}</code>. An environment variable of the same name overrides one.</p>
              <KVRows rows={variables[c.id] ?? []} keyLabel="name" onchange={(rows) => saveLater(c.id, rows)}
                empty={{ icon: 'list', title: 'No collection variables', hint: 'A base URL or a region that belongs to this collection, not to an environment.', add: 'Add variable' }} />
              {#if variableError[c.id]}<p class="err">{variableError[c.id]}</p>{/if}
              <div class="row end">
                <Button variant="ghost" onclick={() => (opened = '')}>Close</Button>
                {#if c.draft}<Button variant="danger" onclick={() => discard(c.id)}>Delete…</Button>{:else}<Button variant="danger" onclick={() => askUnmount(c)}>Unmount…</Button>{/if}
              </div>
            </div>
          {/if}
        {/if}
      </div>
    {/each}
  </div>

  <div><Button variant="link" onclick={() => (adding = adding === 'bundle' ? '' : 'bundle')}>Open a run bundle (.flowi-run)…</Button></div>
</ToolPage>
<style>
  .wide { grid-column: 1 / -1; }
  .ask { display: flex; gap: var(--sp-2); align-items: flex-end; flex-direction: row; }
  .ask :global(.f) { flex: 1; }
  .path { color: var(--muted); font: var(--fs-sm) var(--mono); overflow-wrap: anywhere; }
  .details { display: flex; flex-direction: column; gap: var(--sp-2); border-top: 1px solid var(--line); padding-top: var(--sp-2-5); font-size: var(--fs-sm); }
  .details code { font-size: var(--fs-sm); }
  .note { flex-direction: column; align-items: flex-start; }
  .ok { color: var(--ok); }
  .bad { color: var(--fail-text); }
</style>
