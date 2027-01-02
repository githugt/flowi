<script lang="ts">
  import { folding } from '$lib/ui/motion'
  import Field from '../ui/Field.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Verb from '../display/Verb.svelte'
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { ImportService, SystemService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ImportView } from '$lib/app/types'
  import FileTree from '../shell/FileTree.svelte'
  import Icon from '../display/Icon.svelte'
  import Pill from '../display/Pill.svelte'
  import Stat from '../display/Stat.svelte'
  import Tile from '../display/Tile.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import { buildFileTree } from '$lib/tree/filetree'
  import { ui } from '$lib/app/ui.svelte'
  import { app } from '$lib/app/app.svelte'
  import { askSecret } from '$lib/secrets/ask.svelte'
  import { DEFAULT_EXISTING, EXISTING_CHOICES, kindMarks } from '$lib/collection/importkinds'
  import { allDuplicateOptions, changeCounts, changesExisting, duplicateNote, duplicateOptions, duplicatesByRel, groupFiles, importLabel, previewState, supportingFiles, type ExistingMode, type PreviewEntry } from '$lib/collection/importpreview'
  import { nodeById, collectionRoot, firstOfKind } from '$lib/tree/treewalk'

  // The preview is of the source chosen or pasted: it appears by itself a moment after the source, the kind, the
  // target or the overlays change (Go does the waiting), and "Refresh" reads it again.
  let view = $state<ImportView | null>(null)
  const fileTree = $derived(buildFileTree(view?.files ?? []))
  let file = $state('')
  let overlay = $state('')
  let existing = $state(DEFAULT_EXISTING)
  let showItems = $state(true)
  let opened = $state<string[]>([]) // the grouped reports of what does not carry over that are spread out
  let valued = $state<string[]>([]) // secrets given a value from the result
  async function setValue(u: { secret: string; environment: string }) {
    const choice = await askSecret({ name: u.secret, fixedName: true, forEnv: u.environment, needsValue: true })
    if (choice?.kind !== 'secret') return
    valued = [...valued, u.environment + '/' + u.secret]
    ui.toast(`Stored ${choice.name} in ${(choice.stored ?? [u.environment]).join(', ')}`)
  }
  let pasteBox = $state<HTMLTextAreaElement>()
  let pasteHint = $state('')
  let boxWanted = $state(false) // the box to paste into, when the clipboard cannot be read
  const shown = $derived(view ? previewState(view) : 'waiting')
  const groups = $derived(groupFiles(view?.files ?? [], existing as ExistingMode))
  const supporting = $derived(supportingFiles(view?.files ?? []))
  const duplicates = $derived(view?.duplicates ?? [])
  const dupByRel = $derived(duplicatesByRel(duplicates))

  // Importing that changes a request the collection has says first what it would change; the import can be undone after.
  async function doImport() {
    if (!view) return
    const partial = view.skipped > 0
    if (!changesExisting(duplicates)) return void ImportService.Import(existing, partial)
    const changes = await ImportService.Changes().catch(() => [])
    if (!changes.length) return void ImportService.Import(existing, partial)
    const verb = (a: string) => (a === 'overwrite' ? 'Replace' : a === 'version' ? 'Add a version to' : 'Add a scenario to')
    const text = changes.map((c) => `${verb(c.action)} ${c.request}${c.lines.map((l) => `\n   · ${l}`).join('')}`).join('\n')
    ui.confirm('Change requests you have?', `${text}\n\nYou can undo this right after.`, () => void ImportService.Import(existing, partial), 'Import', false)
  }
  // Where to go next once an import is done: the first request of the place it went into.
  const firstRequest = $derived.by(() => {
    if (!view?.done || !view.wrote) return undefined
    const place = nodeById(app.tree?.roots, view.targetRow) ?? collectionRoot(app.tree?.roots, view.collection)
    return firstOfKind('request', place?.children ?? [])
  })

  onMount(() =>
    live<ImportView>('import', () => ImportService.State(), (v) => {
      if (!view) file = v.file
      view = v
    }),
  )

  // The chooser the new-request and Save dialogs use: a collection, or a folder in it at any depth; it can make both.
  function chooseTarget(make?: 'collection') {
    ui.place = {
      make,
      title: 'Import into',
      action: 'Choose',
      tree: 'requests',
      note: 'A collection, or a folder in it. New folder makes one inside the place you chose, so folders can be nested.',
      row: view?.targetRow || undefined,
      done: (row) => ImportService.SetTarget(row),
    }
  }

  // Back to choosing a file: the pasted text is let go.
  function usePath() {
    file = ''
    ImportService.SetPaste('')
    ImportService.SetFile('')
  }

  function startOver() {
    file = ''
    overlay = ''
    pasteHint = ''
    boxWanted = false
    ImportService.StartOver()
  }

  async function browse() {
    const what = `Choose what to import`
    try {
      const picked = kind?.source === 'folder' ? await SystemService.PickFolder(what) : await SystemService.PickFile(what)
      if (picked) file = picked
    } catch {
      // no dialogs in this build: the path is typed
    }
  }

  // A file dropped here has a name and no path, so its text goes to Go, which recognises it by both.
  let over = $state(false)
  async function drop(e: DragEvent) {
    e.preventDefault()
    over = false
    const dropped = e.dataTransfer?.files?.[0]
    if (!dropped) return
    try {
      await ImportService.Drop(dropped.name, await dropped.text())
    } catch (err) {
      ui.toast(String((err as Error)?.message ?? err).replace(/^Error: /, ''), 'error')
    }
  }
  const carriesFiles = (e: DragEvent) => [...(e.dataTransfer?.types ?? [])].includes('Files')
  // A paste anywhere on the screen is the source, unless it goes into a box.
  function pasteAnywhere(e: ClipboardEvent) {
    if (e.target instanceof HTMLElement && e.target.closest('input, textarea, select, [contenteditable="true"]')) return
    const text = e.clipboardData?.getData('text/plain')
    if (!text || kind?.source === 'folder') return
    e.preventDefault()
    ImportService.SetPaste(text)
  }

  // The system clipboard, when the window may read it; otherwise the box takes a paste with the keyboard.
  async function pasteFromClipboard() {
    pasteHint = ''
    try {
      const text = await navigator.clipboard.readText()
      if (text) return void ImportService.SetPaste(text)
      pasteHint = 'The clipboard is empty.'
    } catch {
      pasteHint = 'This window may not read the clipboard: click in the box and paste with the keyboard.'
      boxWanted = true
      queueMicrotask(() => pasteBox?.focus())
    }
  }

  const kind = $derived(view?.kinds.find((k) => k.id === view?.kind))
  const kindName = $derived(view?.detected ?? kind?.label ?? '')
  const counts = $derived(changeCounts(view?.files ?? []))
  const sourceName = $derived(view?.pasted ? 'Pasted text' : (view?.file.replace(/[/\\]+$/, '').split(/[/\\]/).pop() ?? ''))
  const MARK: Record<string, { sign: string; tone: string }> = { new: { sign: '+', tone: 'var(--c-green)' }, differs: { sign: '~', tone: 'var(--c-amber)' }, same: { sign: '=', tone: 'var(--muted)' }, remove: { sign: '−', tone: 'var(--fail)' } }
  const tickable = (kind: string) => kind === 'request' || kind === 'flow'
  const unchanged = (e: PreviewEntry) => e.status === 'same' && !dupByRel.has(e.rel)

  // A path chosen in the dialog or typed goes to Go once typing pauses.
  let timer: ReturnType<typeof setTimeout>
  $effect(() => {
    const f = file
    clearTimeout(timer)
    timer = setTimeout(() => f !== view?.file && ImportService.SetFile(f), 250)
  })
</script>

{#snippet setUp(done: boolean)}
  {#if view?.setUp.length}
    <div class="banner ok setup">
      <div>
        <strong>Set up for you</strong>
        <ul>
          {#each view.setUp as u (u.label + u.name)}
            <li>
              {#if u.label === 'Environment'}Environment <b>{u.name}</b>: <span class="mono">{u.text}</span>
              {:else if u.label === 'Auth'}Auth <b>{u.name}</b>: {u.text}
              {:else}<b class="mono">{u.name}</b>: {u.text}{/if}
              {#if done && u.secret}
                {#if valued.includes(u.environment + '/' + u.secret)}<span class="muted">value set</span>
                {:else}<Button small onclick={() => void setValue(u)}>Set the value</Button>{/if}
              {/if}
            </li>
          {/each}
        </ul>
      </div>
    </div>
  {/if}
{/snippet}

<!-- On the document, so it runs before the window's "this looks like a document" offer, which then leaves it alone. -->
<svelte:document onpaste={pasteAnywhere} />
<svelte:window ondragover={(e) => carriesFiles(e) && e.preventDefault()} ondrop={(e) => carriesFiles(e) && e.preventDefault()} />

{#if view}
  <ToolPage title="Import" sub="Nothing is written until you press Import" tone="var(--c-teal)">
    {#snippet actions()}
      <Segmented label="Where to import" items={[{ id: 'into', label: `Into ${view!.target || '…'}`, title: 'Choose a collection or a folder in it' }, { id: 'new', label: 'New collection' }]} value="into" onpick={(v) => chooseTarget(v === 'new' ? 'collection' : undefined)} />
    {/snippet}

    <div class="split s2">
      <div class="col">
        <div
          class="drop big"
          class:over
          role="group"
          aria-label="What to import"
          ondragover={(e) => { if (!carriesFiles(e)) return; e.preventDefault(); over = true }}
          ondragleave={() => (over = false)}
          ondrop={drop}
        >
          <Tile icon="import" tone="var(--c-teal)" size={56} />
          <h3>Drop a file here</h3>
          {#if view.pasted}
            <small>Importing the text you pasted.</small>
            <Button variant="link" onclick={usePath}>Choose a file instead</Button>
          {:else}
            <small>or paste anywhere on this screen</small>
            <input class="mono" bind:value={file} spellcheck="false" aria-label={kind?.source === 'folder' ? 'Folder to import' : 'File to import, or an http(s) URL'} placeholder={kind?.source === 'folder' ? '/path/to/folder' : 'https://api.example.com/openapi.yaml'} />
          {/if}
          {#if kind?.source !== 'folder' && (view.pasted || boxWanted)}
            <details class="pasted" open={boxWanted}>
              <summary>See or edit the text</summary>
              <textarea bind:this={pasteBox} class="mono" value={view.paste} oninput={(e) => ImportService.SetPaste(e.currentTarget.value)} spellcheck="false" aria-label="Pasted text to import"></textarea>
            </details>
          {/if}
          <div class="row">
            <Button variant="primary" onclick={browse}><Icon name="folder" size="sm" />Browse…</Button>
            {#if kind?.source !== 'folder'}<Button onclick={pasteFromClipboard}><Icon name="file" size="sm" />Paste</Button>{/if}
          </div>
          {#if pasteHint}<small role="status">{pasteHint}</small>{/if}
        </div>

        <div class="srcs" role="group" aria-label="Kind of source">
          {#each kindMarks(view.kinds) as k (k.id)}
            <button type="button" style:--c={k.tone} class:sel={view.kind === k.id} aria-pressed={view.kind === k.id} title="Read the source as {k.label}" onclick={() => ImportService.SetKind(k.id)}><Icon name={k.icon} size="xs" />{k.label}</button>
          {/each}
        </div>

        {#if kind?.overlay}
          <details>
            <summary>Overlay: fixes applied before the import</summary>
            <Field label="File or URL, several separated by ;">
              <TextInput bind:value={overlay} label="Overlay" oninput={() => ImportService.SetOverlay(overlay)} />
            </Field>
          </details>
        {/if}
      </div>

      <section class="card" aria-label="Preview">
        {#if shown === 'waiting'}
          <p class="muted" role="status" data-testid="preview-waiting">{view.waiting || 'Reading the source in a moment…'}</p>
        {:else if shown === 'reading'}
          <p class="muted" role="status" data-testid="preview-reading">Reading the source…</p>
        {:else if shown === 'failed'}
          <div class="banner bad" role="alert" data-testid="preview-failed">
            <Icon name="alert" size="sm" />
            <div>
              <strong>No preview: this cannot be imported as {kindName || 'this kind'}.</strong>
              <div>{view.error}</div>
              <div class="muted small">Check that the kind picked on the left matches the source, then refresh.</div>
            </div>
          </div>
          <div class="row end"><Button small onclick={() => ImportService.Preview()} disabled={view.previewing || !view.canPreview}>Refresh</Button></div>
        {:else if shown === 'ready'}
          <div class="row between">
            <h3 class="source">{sourceName}</h3>
            {#if view.detected}<Pill tone="var(--c-green)" icon="check" title={`Recognised ${view.detected}: the kind is set to match`}>{view.detected}</Pill>{:else}<Pill tone="var(--muted)">{kindName}</Pill>{/if}
          </div>
          <div class="stats mini">
            <Stat value={String(counts.fresh)} label="new" tone="var(--c-green)" />
            <Stat value={String(counts.changed)} label="changed" tone="var(--c-amber)" />
            <Stat value={String(counts.same)} label="same" tone="var(--muted)" />
          </div>
          {@render setUp(false)}
          {#if view.lossy.length}
            <div class="banner warn">
              <div>
                <strong>What does not carry over</strong>
                <ul>
                  {#each view.lossy as l (l.text)}
                    <li>
                      {l.text}
                      {#if l.lines.length}
                        <Button variant="link" small aria-expanded={opened.includes(l.text)} onclick={() => (opened = opened.includes(l.text) ? opened.filter((t) => t !== l.text) : [...opened, l.text])}>{opened.includes(l.text) ? 'Hide' : 'Show'}</Button>
                        {#if opened.includes(l.text)}<ul>{#each l.lines as line}<li>{line}</li>{/each}</ul>{/if}
                      {/if}
                    </li>
                  {/each}
                </ul>
              </div>
            </div>
          {/if}
          {#if duplicates.length > 1}
            <Field label={`${duplicates.length} requests do what ones you have do`}>
              <Select size="sm" label="What to do with all of them" value="" onchange={(ev) => { ImportService.SetActionAll(ev.currentTarget.value); ev.currentTarget.value = '' }}>
                <option value="">Choose for all…</option>
                {#each allDuplicateOptions as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
              </Select>
            </Field>
          {/if}
          <div class="list">
            {#each groups as g (g.kind)}
              {#if groups.length > 1}<h4>{g.title} ({g.entries.length})</h4>{/if}
              <ul class="tree" aria-label={g.title}>
                {#each g.entries as e (e.path)}
                  {@const dup = dupByRel.get(e.rel)}
                  <li>
                    <div class="entry" title={e.name}>
                      {#if tickable(g.kind)}
                        <Checkbox label="Import {e.name}" checked={!e.left && !unchanged(e)} disabled={unchanged(e)} onchange={(on) => ImportService.SetLeftOut(e.rel, !on)} />
                      {/if}
                      <b class="sign" style:color={MARK[e.status]?.tone} title={e.note}>{MARK[e.status]?.sign}</b>
                      {#if e.verb}<Verb verb={e.verb} short />{/if}
                      <span class="path mono">{e.path}</span>
                      <!-- Before: "get-books-id" here was "Get one book" after the import. -->
                      {#if e.name && e.name !== e.path.split('/').pop()}<span class="called">{e.name}</span>{/if}
                      {#if e.status !== 'new' && e.status !== 'same'}<span class="note {e.tone}">{e.note}</span>{/if}
                    </div>
                    {#if dup}
                      <div class="dup">
                        <span class="dupnote"><Icon name="alert" size="xs" /> {duplicateNote(dup)}</span>
                        <Select size="sm" label="What to do with {e.name}" value={dup.action} onchange={(ev) => ImportService.SetAction(dup.rel, ev.currentTarget.value)}>
                          {#each duplicateOptions(dup) as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
                        </Select>
                      </div>
                    {/if}
                  </li>
                {/each}
              </ul>
            {/each}
            {#if groups.length === 0}<p class="muted">The source makes no requests or flows.</p>{/if}
          </div>
          {#if view.items.length}
            <div>
              <Button variant="link" aria-expanded={showItems} onclick={() => (showItems = !showItems)}><Icon name={showItems ? 'chevd' : 'chevr'} size="xs" /> Report ({view.items.length})</Button>
              {#if showItems}
                {#each view.items as it}
                  <div class="item" class:skipped={it.skipped}>
                    <strong>{it.name}</strong>{#if it.skipped}<span class="tag">cannot be imported</span>{/if}
                    {#each it.problems as p}
                      <div class="prob {p.severity}">{p.text}{#if p.where}{' '}<span class="muted">({p.where})</span>{/if}{#if p.hint}<div class="muted">{p.hint}</div>{/if}
                        {#if p.excerpt?.length}<pre>{p.excerpt.join('\n')}</pre>{/if}</div>
                    {/each}
                  </div>
                {/each}
              {/if}
            </div>
          {/if}
          <details use:folding class="all">
            <summary>All {view.files.length} files{supporting.length ? `, including ${supporting.length} that support the import` : ''}</summary>
            <div class="files"><FileTree nodes={fileTree} /></div>
          </details>
          {#if view.existing}
            <Field label={`${view.existing} file(s) already exist`}>
              <Select bind:value={existing}>
                {#each EXISTING_CHOICES as c (c.id)}<option value={c.id}>{c.label}</option>{/each}
              </Select>
            </Field>
          {/if}
          <div class="row end">
            <Button variant="ghost" onclick={() => ImportService.Preview()} disabled={view.previewing} title="Read the source again, for a file that changed">Refresh</Button>
            <Button variant="primary" disabled={!view.canImport} onclick={doImport}><Icon name="import" size="sm" />{importLabel(view.files, existing as ExistingMode, view.skipped, duplicates)}</Button>
          </div>
        {:else}
          <div class="banner {view.wrote > 0 ? 'ok' : 'warn'}" role="status" data-testid="import-result">
            <Icon name={view.wrote > 0 ? 'check' : 'alert'} size="sm" />
            <div>
              <strong>{view.done}</strong>
              {#if view.notes.length}<ul>{#each view.notes as n}<li>{n}</li>{/each}</ul>{/if}
              {#if view.details.length}<ul class="muted">{#each view.details as d}<li>{d}</li>{/each}</ul>{/if}
              {#if view.notice}<div class="muted">{view.notice}</div>{/if}
            </div>
          </div>
          {@render setUp(true)}
          <div class="row wrap">
            {#if view.undoable}<Button onclick={() => ImportService.Undo()} title="Put back what was replaced and take away the versions that were added">Undo</Button>{/if}
            <span class="grow"></span>
            <Button onclick={() => app.openScreen('screen:manager', 'Collections')}>Collections</Button>
            <Button onclick={startOver}>Import something else</Button>
            {#if firstRequest}<Button variant="primary" onclick={() => app.open(firstRequest!)}>Open {firstRequest.label}</Button>{/if}
          </div>
        {/if}
      </section>
    </div>
  </ToolPage>
{/if}

<style>
  .drop input { width: 100%; }
  .pasted { width: 100%; }
  textarea { box-sizing: border-box; width: 100%; min-height: 90px; font: var(--fs-sm) var(--mono); resize: vertical; }
  .source { overflow-wrap: anywhere; }
  ul { margin: var(--sp-1) 0 0; padding-left: var(--sp-5); }
  ul.tree { list-style: none; margin: 0; padding: 0; }
  .tree li { border-bottom: 1px solid var(--line); }
  .entry { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-1); }
  .sign { width: 1ch; flex: none; }
  .path { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .note { font-size: var(--fs-sm); color: var(--muted); }
  .note.warn { color: var(--warn); }
  .called { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); font-size: var(--fs-sm); }
  .dup { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); flex-wrap: wrap; padding: 0 var(--sp-1) var(--sp-1-5) var(--sp-5); }
  .dupnote { display: inline-flex; align-items: center; gap: var(--sp-1); color: var(--warn); font-size: var(--fs-sm); }
  .item { border-left: 2px solid var(--line); padding: var(--sp-0-5) var(--sp-2-5); margin: var(--sp-1) 0; font-size: var(--fs-sm); }
  .item.skipped { border-color: var(--fail); }
  .tag { margin-left: var(--sp-2); color: var(--fail-text); }
  .prob.error { color: var(--fail-text); }
  .prob.warning { color: var(--warn); }
  pre { margin: var(--sp-0-5) 0; font: var(--fs-sm) var(--mono); white-space: pre-wrap; }
  .files { max-height: 320px; overflow: auto; border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-1-5) var(--sp-2-5); margin-top: var(--sp-1); }
</style>
