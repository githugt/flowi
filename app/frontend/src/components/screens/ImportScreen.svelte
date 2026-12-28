<script lang="ts">
  import { folding } from '$lib/ui/motion'
  import ScreenPage from '../display/ScreenPage.svelte'
  import Field from '../ui/Field.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Button from '../ui/Button.svelte'
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { ImportService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ImportView } from '$lib/app/types'
  import PathField from '../ui/PathField.svelte'
  import Verb from '../display/Verb.svelte'
  import FileTree from '../shell/FileTree.svelte'
  import Icon from '../display/Icon.svelte'
  import { buildFileTree } from '$lib/tree/filetree'
  import { ui } from '$lib/app/ui.svelte'
  import { app } from '$lib/app/app.svelte'
  import { DEFAULT_EXISTING, EXISTING_CHOICES, groupKinds } from '$lib/collection/importkinds'
  import { allDuplicateOptions, changesExisting, duplicateNote, duplicateOptions, duplicatesByRel, groupFiles, importLabel, previewState, supportingFiles, type ExistingMode } from '$lib/collection/importpreview'
  import { nodeById, collectionRoot, firstOfKind } from '$lib/tree/treewalk'

  // The preview is of the source chosen or pasted: it appears by itself a moment after the source, the kind, the
  // target or the overlays change (Go does the waiting), and "Refresh" reads it again.
  let view = $state<ImportView | null>(null)
  const fileTree = $derived(buildFileTree(view?.files ?? []))
  let file = $state('')
  let overlay = $state('')
  let existing = $state(DEFAULT_EXISTING)
  let showItems = $state(true)
  let pasteBox = $state<HTMLTextAreaElement>()
  let pasteHint = $state('')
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
  function chooseTarget() {
    ui.place = {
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
    ImportService.StartOver()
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
      pasteBox?.focus()
    }
  }

  const kind = $derived(view?.kinds.find((k) => k.id === view?.kind))
  const kindName = $derived(view?.detected ?? kind?.label ?? '')

  // A path chosen in the dialog or typed goes to Go once typing pauses.
  let timer: ReturnType<typeof setTimeout>
  $effect(() => {
    const f = file
    clearTimeout(timer)
    timer = setTimeout(() => f !== view?.file && ImportService.SetFile(f), 250)
  })
</script>

{#if view}
  <ScreenPage width={860} column>
    <p class="note">Import an API description or a collection from another tool. Choose or paste it and the preview shows what would be imported; nothing is written until you press Import.</p>
    {#if view.pasted}
      <div class="pasted">
        <span>Importing the text you pasted.</span>
        <Button variant="link" onclick={usePath}>Choose a file instead</Button>
      </div>
    {:else}
      <PathField bind:value={file} kind={kind?.source === 'folder' ? 'folder' : 'file'} label={kind?.source === 'folder' ? 'Folder to import' : 'File to import, or an http(s) URL'} title="Choose what to import" />
    {/if}
    {#if kind?.source !== 'folder'}
      <Field label="…or paste the text here (a document, a curl command, a .http file, a Mermaid flowchart)">
        <textarea bind:this={pasteBox} value={view.paste} oninput={(e) => ImportService.SetPaste(e.currentTarget.value)} spellcheck="false" aria-label="Pasted text to import"></textarea>
      </Field>
      <div class="actions">
        <Button small onclick={pasteFromClipboard}>Paste from clipboard</Button>
        {#if view.paste}<Button small variant="ghost" onclick={usePath}>Clear the text</Button>{/if}
        {#if pasteHint}<span class="muted" role="status">{pasteHint}</span>{/if}
      </div>
    {/if}
    <div class="grid">
      <Field label="Kind">
        <Select value={view.kind} onchange={(e) => ImportService.SetKind(e.currentTarget.value)}>
          {#each groupKinds(view.kinds) as g (g.title)}
            <optgroup label={g.title}>{#each g.kinds as k (k.id)}<option value={k.id}>{k.label}</option>{/each}</optgroup>
          {/each}
        </Select>
      </Field>
      <div class="f"><span>Into</span>
        <button type="button" class="choose" onclick={chooseTarget} title="Choose a collection or a folder in it, or make a new one" aria-label={`Import into: ${view.target || 'choose a place'}`}>
          {view.target || 'Choose a collection…'}<span class="chev"><Icon name="chevd" size="xs" /></span>
        </button>
      </div>
    </div>

    {#if view.detected}<p class="note" role="status">Recognised {view.detected}: the kind is set to match. Change it above if that is wrong.</p>{/if}
    {#if kind?.overlay}
      <Field label="Overlay (fixes applied before the import): file(s) or URL(s), separated by ;">
        <TextInput bind:value={overlay} label="Overlay" oninput={() => ImportService.SetOverlay(overlay)} />
      </Field>
    {/if}

    {#if shown === 'waiting'}
      <p class="muted" role="status" data-testid="preview-waiting">{view.waiting || 'Reading the source in a moment…'}</p>
    {:else if shown === 'reading'}
      <p class="muted" role="status" data-testid="preview-reading">Reading the source…</p>
    {:else if shown === 'failed'}
      <div class="callout fail" role="alert" data-testid="preview-failed">
        <div>
          <strong>No preview: this cannot be imported as {kindName || 'this kind'}.</strong>
          <div>{view.error}</div>
          <div class="muted">Check that the kind above matches the source, then refresh.</div>
        </div>
        <Button small onclick={() => ImportService.Preview()} disabled={view.previewing || !view.canPreview}>Refresh</Button>
      </div>
    {:else if shown === 'ready'}
      <div class="head">
        <h3>Preview <span class="muted">{view.summary}</span></h3>
        <Button small onclick={() => ImportService.Preview()} disabled={view.previewing} title="Read the source again, for a file that changed">Refresh</Button>
      </div>
      <p class="note" data-testid="preview-into">{kindName} will be imported into <strong>{view.target}</strong>. Nothing has been written yet.</p>
      {#if view.lossy.length}
        <h4>What does not carry over</h4>
        <ul>{#each view.lossy as l}<li>{l}</li>{/each}</ul>
      {/if}
      {#if duplicates.length > 1}
        <Field label={`${duplicates.length} requests do what ones you have do`}>
          <Select size="sm" label="What to do with all of them" value="" onchange={(ev) => { ImportService.SetActionAll(ev.currentTarget.value); ev.currentTarget.value = '' }}>
            <option value="">Choose for all…</option>
            {#each allDuplicateOptions as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
          </Select>
        </Field>
      {/if}
      {#each groups as g (g.kind)}
        <h4>{g.title} ({g.entries.length})</h4>
        <ul class="entries" aria-label={g.title}>
          {#each g.entries as e (e.path)}
            {@const dup = dupByRel.get(e.rel)}
            <li>{#if e.verb}<Verb verb={e.verb} />{/if}<span class="ename">{e.name}</span><span class="epath">{e.path}</span><span class="enote {e.tone}">{e.note}</span>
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
      {#if view.items.length}
        <h4><button class="link" onclick={() => (showItems = !showItems)}><Icon name={showItems ? 'chevd' : 'chevr'} size="xs" /> Report ({view.items.length})</button></h4>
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
      <div class="actions">
        <Button variant="primary" disabled={!view.canImport} onclick={doImport}>
          {importLabel(view.files, existing as ExistingMode, view.skipped, duplicates)}
        </Button>
      </div>
    {:else}
      <div class="callout" class:ok={view.wrote > 0} class:warn={view.wrote === 0} role="status" data-testid="import-result">
        <div>
          <strong>{view.done}</strong>
          {#if view.notes.length}<ul class="notes">{#each view.notes as n}<li>{n}</li>{/each}</ul>{/if}
          {#if view.details.length}<ul class="details">{#each view.details as d}<li>{d}</li>{/each}</ul>{/if}
          {#if view.notice}<div class="muted">{view.notice}</div>{/if}
        </div>
        {#if view.undoable}<Button small onclick={() => ImportService.Undo()} title="Put back what was replaced and take away the versions that were added">Undo</Button>{/if}
      </div>
      <div class="actions">
        {#if firstRequest}<Button variant="primary" onclick={() => app.open(firstRequest!)}>Open {firstRequest.label}</Button>{/if}
        <Button onclick={() => app.openScreen('screen:manager', 'Collections')}>Collections</Button>
        <Button onclick={startOver}>Import something else</Button>
      </div>
    {/if}
  </ScreenPage>
{/if}

<style>
  .note { color: var(--muted); margin: 0; }
  .grid { display: grid; grid-template-columns: 1fr 1fr; gap: var(--sp-3); }
  .f { display: flex; flex-direction: column; gap: var(--sp-1); color: var(--muted); font-size: var(--fs-sm); }
  .choose { min-height: var(--ctl-h); display: flex; justify-content: space-between; align-items: center; gap: var(--sp-2); text-align: left; background: var(--panel); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-1-5) var(--sp-2); font: inherit; }
  .choose:hover { border-color: var(--accent); }
  .chev { display: inline-flex; color: var(--muted); }
  .pasted { display: flex; align-items: center; gap: var(--sp-2); }
  textarea { min-height: 90px; font: var(--fs-sm) var(--mono); resize: vertical; }
  .actions { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .head { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); margin-top: var(--sp-3); }
  .link { display: inline-flex; align-items: center; gap: var(--sp-1); background: none; border: 0; color: var(--text); padding: 0; font: inherit; font-weight: var(--fw-strong); }
  h3 { margin: 0; }
  h4 { margin: var(--sp-2) 0 var(--sp-0-5); font-size: var(--fs-sm); }
  .muted { color: var(--muted); font-weight: var(--fw-normal); font-size: var(--fs-sm); }
  .callout { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--sp-3); padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); border: 1px solid var(--line); font-size: var(--fs-sm); }
  .callout.fail { background: var(--fail-t); border-color: var(--fail); }
  .callout.ok { background: var(--ok-t); border-color: var(--ok); }
  .callout.warn { background: var(--warn-t); border-color: var(--warn); }
  .notes { margin: var(--sp-1) 0 0; padding-left: calc(var(--sp-4) + var(--sp-0-5)); color: var(--text); }
  .details { margin: var(--sp-1) 0 0; padding-left: calc(var(--sp-4) + var(--sp-0-5)); color: var(--muted); }
  ul { margin: 0; padding-left: calc(var(--sp-4) + var(--sp-0-5)); color: var(--muted); font-size: var(--fs-sm); }
  ul.entries { list-style: none; padding: 0; border: 1px solid var(--line); border-radius: var(--r-md); }
  /* Four columns: the method (a request has one, a flow none), the name, the path and the note. The name keeps column 2
     so a flow lines up with the requests.
     Before: three columns for four items, so the method chip took the name's wide column and the note wrapped below. */
  .entries li { display: grid; grid-template-columns: auto minmax(0, 1.2fr) minmax(0, 1.4fr) auto; gap: var(--sp-3); align-items: baseline; padding: var(--sp-1) var(--sp-2-5); border-top: 1px solid var(--line); color: var(--text); }
  .entries li:first-child { border-top: 0; }
  .ename { grid-column: 2; font-weight: var(--fw-strong); overflow-wrap: anywhere; }
  .epath { font: var(--fs-sm) var(--mono); color: var(--muted); overflow-wrap: anywhere; }
  .enote { font-size: var(--fs-sm); white-space: nowrap; }
  /* A request the collection has: what it duplicates, and the choice, under the request's own columns. */
  .dup { grid-column: 2 / -1; display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); flex-wrap: wrap; }
  .dupnote { display: inline-flex; align-items: center; gap: var(--sp-1); color: var(--warn); font-size: var(--fs-sm); }
  .enote.ok { color: var(--ok); }
  .enote.warn { color: var(--warn); }
  .enote.muted { color: var(--muted); }
  .item { border-left: 2px solid var(--line); padding: var(--sp-0-5) var(--sp-2-5); margin: var(--sp-1) 0; font-size: var(--fs-sm); }
  .item.skipped { border-color: var(--fail); }
  .tag { margin-left: var(--sp-2); color: var(--fail-text); font-size: var(--fs-sm); }
  .prob.error { color: var(--fail-text); }
  .prob.warning { color: var(--warn); }
  pre { margin: var(--sp-0-5) 0; font: var(--fs-sm) var(--mono); white-space: pre-wrap; }
  .all summary { cursor: pointer; color: var(--muted); font-size: var(--fs-sm); }
  .files { max-height: 320px; overflow: auto; border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-1-5) var(--sp-2-5); margin-top: var(--sp-1); }
</style>
