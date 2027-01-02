<script lang="ts">
  // A notebook opened as a tab: a Markdown page with live blocks. Reading it runs nothing; Run runs one block (with the
  // blocks above it that it uses), Run all runs them in order. Each block is a form of what its request or flow needs,
  // and in the Advanced view the checks it makes on the answer, folded away until asked for. Edit text shows the page's
  // own Markdown for the person who would rather write it.
  // Every change (a form value, a block added or removed, a word typed) changes a draft of the page and nothing else: the
  // tab says it is unsaved, Undo steps back, Read shows the draft as it would be, and the file is written by Save.
  // Before: a block added with "+ Add block" or a form value was written to the file at once, and Read could not be
  // reached from Edit text without saving.
  import { onMount, untrack } from 'svelte'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'
  import { latest } from '$lib/app/latest'
  import { copy } from '$lib/ui/clip'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { NotebooksService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { notebooks } from '$lib/notebooks/notebooks.svelte'
  import { notebookDrafts as drafts } from '$lib/notebooks/drafts.svelte'
  import { draftChanged, draftOf, formOf, notebookOf, runSet, runSummary, type BlockDraft } from '$lib/notebooks/notebooks'
  import type { NotebookNeed, NotebookPage, NotebookResult, NotebookTarget } from '$lib/app/types'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import Modal from '../ui/Modal.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Icon from '../display/Icon.svelte'
  import Markdown from '../display/Markdown.svelte'
  import NotebookBlock from './NotebookBlock.svelte'
  import TargetPicker from './TargetPicker.svelte'

  let { node }: { node: string } = $props()
  const id = $derived(notebookOf(node))

  let page = $state<NotebookPage | null>(null)
  let loadError = $state('')
  let needs = $state<Record<number, NotebookNeed[]>>({})
  let blockDrafts = $state<Record<number, BlockDraft>>({})
  let results = $state<Record<number, NotebookResult>>({})
  let blockErrors = $state<Record<number, string>>({})
  let running = $state<number | 'all' | null>(null)
  let busy = $state(false)
  let mode = $state<'read' | 'text'>('read')
  let stopAtFirst = $state(true)
  let keepResults = $state(false)
  let ranNote = $state('')

  const text = $derived(drafts.text(node))
  const dirty = $derived(drafts.isDirty(node))
  const scope = $derived(notebooks.view.scopes.find((s) => s.scope === id?.scope))
  const targets = $derived<NotebookTarget[]>(scope?.targets ?? [])
  const environments = $derived(app.tree?.environments ?? [])
  const env = $derived(app.tree?.selected ?? '')
  const advanced = $derived(app.advanced)
  const blocks = $derived(page?.blocks ?? [])

  const fail = (e: unknown) => ui.toast(errorText(e), 'error')

  // A form's edit becomes a change of the draft a moment after the last key, as one step for Undo.
  const timers: Record<number, ReturnType<typeof setTimeout>> = {}
  const pending = (index: number) => index in timers || !!blockErrors[index]

  // The page is what the draft's text makes. It is read again whenever the text changes, whoever changed it.
  const reading = latest()
  async function show() {
    if (!id) return
    const mine = reading()
    try {
      const p = (await NotebooksService.Preview(id.scope, id.name, drafts.text(node))) as NotebookPage
      if (!mine()) return
      page = p
      loadError = ''
      // A block whose form has an edit that is not in the text yet (typed a moment ago, or refused) keeps its form.
      const next: Record<number, BlockDraft> = {}
      for (const b of p.blocks) next[b.index] = pending(b.index) && blockDrafts[b.index] && draftChanged(b, blockDrafts[b.index]) ? blockDrafts[b.index] : draftOf(b)
      blockDrafts = next
      void loadNeeds(p, mine)
    } catch (e) {
      if (!mine()) return
      page = null
      loadError = errorText(e)
    }
  }
  async function loadNeeds(p: NotebookPage, mine: () => boolean) {
    const next: Record<number, NotebookNeed[]> = {}
    const at = drafts.text(node)
    await Promise.all(
      p.blocks.map(async (b) => {
        if (b.problem) return
        try {
          next[b.index] = ((await NotebooksService.Needs(p.scope, at, b.kind, b.target, b.index)) ?? []) as NotebookNeed[]
        } catch {
          next[b.index] = [] // a request that is gone has the block's own problem when it runs; the form just has no rows
        }
      }),
    )
    if (mine()) needs = next
  }

  async function open() {
    if (!id) return
    try {
      const p = (await NotebooksService.Open(id.scope, id.name)) as NotebookPage
      drafts.begin(node, p.text)
      loadError = ''
    } catch (e) {
      // A notebook that is gone from disk but has a draft is still shown, as a draft.
      if (!drafts.has(node)) {
        page = null
        loadError = errorText(e)
      }
    }
  }

  // A form edit that is still waiting when the tab goes away is dropped, not written into a draft nobody is looking at.
  onMount(() => {
    notebooks.start()
    return settle
  })
  // The tab is for one notebook: its draft is begun from the file, and the page follows the draft's text.
  $effect(() => {
    void node
    untrack(() => {
      results = {}
      blockErrors = {}
      mode = 'read'
      void open()
    })
  })
  $effect(() => {
    void text
    untrack(() => {
      if (drafts.has(node)) void show()
    })
  })

  async function commit(index: number) {
    delete timers[index]
    const b = blocks.find((x) => x.index === index)
    const d = blockDrafts[index]
    if (!b || !d || !draftChanged(b, d)) return
    try {
      const next = await NotebooksService.SetBlock(drafts.text(node), index, formOf(b, d))
      blockErrors = { ...blockErrors, [index]: '' }
      drafts.set(node, next, `block:${index}`)
    } catch (e) {
      blockErrors = { ...blockErrors, [index]: errorText(e) }
    }
  }
  $effect(() => {
    void JSON.stringify(blockDrafts)
    untrack(() => {
      for (const b of blocks) {
        const d = blockDrafts[b.index]
        if (!d || !draftChanged(b, d)) continue
        clearTimeout(timers[b.index])
        timers[b.index] = setTimeout(() => void commit(b.index), 350)
      }
    })
  })
  /** Makes every edit that is waiting a change of the draft now; false when one was refused. */
  async function flush(): Promise<boolean> {
    const waiting = Object.keys(timers).map(Number)
    for (const i of waiting) clearTimeout(timers[i])
    await Promise.all(waiting.map(commit))
    return !Object.values(blockErrors).some(Boolean)
  }
  /** Drops what is waiting and refused: Undo, Redo and Discard go to a text that has its own forms. */
  function settle() {
    for (const i of Object.keys(timers).map(Number)) {
      clearTimeout(timers[i])
      delete timers[i]
    }
    blockErrors = {}
  }
  const undo = () => (settle(), drafts.undo(node))
  const redo = () => (settle(), drafts.redo(node))
  const discard = () => (settle(), drafts.discard(node), (results = {}))
  const save = () => void app.save(node)

  async function run(index: number | null) {
    if (!id || !page || busy) return
    busy = true
    ranNote = ''
    try {
      if (!(await flush())) return
      const at = drafts.text(node)
      const only = index === null ? [] : runSet(blocks, (i) => blockDrafts[i]?.values ?? {}, index)
      running = index ?? 'all'
      const alongside = only.filter((i) => i !== index)
      if (index !== null && alongside.length) ranNote = `Ran ${alongside.map((i) => blocks.find((b) => b.index === i)?.name).join(', ')} first: ${blocks.find((b) => b.index === index)?.label} uses what ${alongside.length === 1 ? 'it' : 'they'} left.`
      const v = await NotebooksService.Run(id.scope, id.name, at, env, only, index === null ? stopAtFirst : false)
      const next = index === null ? {} : { ...results }
      for (const r of v.results) next[r.index] = r
      results = next
      if (v.cancelled) ui.toast('Stopped.')
      // The results go under their blocks in the page when asked: in the draft, and in the file too when the page had no
      // other change waiting to be saved.
      if (keepResults && v.page && drafts.text(node) === at) {
        const wasClean = !drafts.isDirty(node)
        drafts.set(node, v.page)
        if (wasClean) await app.save(node)
      }
    } catch (e) {
      fail(e)
    } finally {
      running = null
      busy = false
    }
  }
  const stop = () => void NotebooksService.StopRun()

  // Adding a block: a block goes below one (or last), filled in by Go, in the draft.
  let addAt = $state<{ after: number } | null>(null)
  async function addStep(t: NotebookTarget) {
    if (!id || !addAt) return
    const after = addAt.after
    addAt = null
    if (!(await flush())) return
    try {
      const got = await NotebooksService.AddStep(id.scope, drafts.text(node), after, { kind: t.kind, target: t.path })
      results = {}
      drafts.set(node, got.text)
    } catch (e) {
      fail(e)
    }
  }
  async function removeBlock(index: number) {
    const b = blocks.find((x) => x.index === index)
    if (!b) return
    if (!(await flush())) return
    try {
      const next = await NotebooksService.RemoveBlock(drafts.text(node), index)
      results = {}
      drafts.set(node, next)
      ui.toast(`Removed ${b.label || b.target}.`, 'info', { action: { label: 'Undo', run: undo } })
    } catch (e) {
      fail(e)
    }
  }

  // The page's own text: typing changes the draft, and Read shows it.
  const typed = (e: Event) => drafts.set(node, (e.currentTarget as HTMLTextAreaElement).value, 'text')

  // The first heading of the page is its title above; the page does not say it twice.
  function withoutTitle(part: string, first: boolean): string {
    return first ? part.replace(/^\s*#\s+.*\n?/, '') : part
  }
  const firstTextAt = $derived(page?.parts.findIndex((p) => p.block < 0) ?? -1)

  let exportAt = $state<MenuAt | null>(null)
  const exportItems = $derived<MenuItem[]>([
    {
      label: 'Copy as an HTML page',
      detail: 'One file, no script, with the results shown now',
      onselect: async () => {
        if (!id) return
        try {
          await copy(await NotebooksService.HTML(id.name, drafts.text(node)), 'the page')
        } catch (e) {
          fail(e)
        }
      },
    },
    { label: 'Copy the Markdown', onselect: () => void copy(drafts.text(node), 'the Markdown') },
    { label: 'Docs site…', detail: 'Write the notebooks as pages in a folder', onselect: () => id && (ui.publishDocs = { scope: id.scope, only: 'notebooks' }) },
  ])
</script>

<div class="screen">
  {#if loadError}
    <EmptyState icon="docs" title="This notebook could not be opened" hint={loadError} compact />
  {:else if !page}
    <p class="muted pad" role="status">Opening…</p>
  {:else}
    <div class="bar">
      <h2 class="title">{page.title}</h2>
      <span class="count muted">{blocks.length} {blocks.length === 1 ? 'block' : 'blocks'}</span>
      {#if dirty}<span class="unsaved" role="status">Unsaved changes</span>{/if}
      <span class="grow"></span>
      <IconButton icon="undo" label="Undo" disabled={!drafts.canUndo(node)} onclick={undo} />
      <IconButton icon="redo" label="Redo" disabled={!drafts.canRedo(node)} onclick={redo} />
      {#if dirty}
        <Button variant="ghost" onclick={discard}>Discard</Button>
        <Button onclick={save}>Save</Button>
      {/if}
      <Checkbox bind:checked={stopAtFirst}>Stop at the first failure</Checkbox>
      <Segmented items={[{ id: 'read', label: 'Read' }, { id: 'text', label: 'Edit text' }]} value={mode} onpick={(m) => (mode = m as 'read' | 'text')} label="View of the page" />
      {#if running !== null}
        <Button variant="stop" onclick={stop}>Stop</Button>
      {:else}
        <Button variant="go" disabled={busy || !blocks.length || mode === 'text'} onclick={() => void run(null)}><Icon name="play" size="xs" /> Run all</Button>
      {/if}
      <Button aria-haspopup="menu" onclick={(e) => (exportAt = anchorAt(e.currentTarget.getBoundingClientRect(), { gap: 2 }))}>Export <Icon name="chevd" size="xs" /></Button>
    </div>
    {#if exportAt}<Menu at={exportAt} label="Export" items={exportItems} onclose={() => (exportAt = null)} />{/if}

    {#if mode === 'text'}
      <div class="text">
        <p class="muted">The page as it is written. A block is a fenced code block whose language is <code>flowi</code>; the forms write them for you. Read shows it as it will look, before it is saved.</p>
        <textarea value={text} oninput={typed} spellcheck="false" aria-label="Notebook text"></textarea>
      </div>
    {:else}
      <div class="page">
        <div class="column">
          {#each page.parts as part, i (i)}
            {#if part.block < 0}
              {@const shown = withoutTitle(part.text, i === firstTextAt)}
              {#if shown.trim()}<Markdown text={shown} />{/if}
            {:else}
              {@const b = blocks.find((x) => x.index === part.block)}
              {#if b && blockDrafts[b.index]}
                <NotebookBlock
                  block={b}
                  bind:draft={blockDrafts[b.index]}
                  needs={needs[b.index] ?? []}
                  {environments}
                  {advanced}
                  result={results[b.index]}
                  saved={part.saved}
                  running={running === b.index || running === 'all'}
                  busy={busy || running !== null}
                  error={blockErrors[b.index] ?? ''}
                  onrun={() => void run(b.index)}
                  onremove={() => void removeBlock(b.index)}
                  onaddbelow={() => (addAt = { after: b.index })}
                />
              {/if}
            {/if}
          {/each}
          {#if ranNote}<p class="muted note" role="status">{ranNote}</p>{/if}
          <div class="add">
            <Button aria-haspopup="dialog" onclick={() => (addAt = { after: -1 })}><Icon name="plus" size="xs" /> Add block</Button>
            {#if !blocks.length}<span class="muted">Pick a request or flow to run; a form of what it needs is made for you.</span>{/if}
          </div>
        </div>
      </div>
    {/if}
    <div class="foot">
      <span class="muted" role="status">{runSummary(results)}{#if running !== null} · running…{/if}</span>
      <span class="grow"></span>
      <Checkbox bind:checked={keepResults}>Save results in the page</Checkbox>
      <span class="muted">Runs in <strong>{env || 'no environment'}</strong>{#if keepResults}. Results are kept in the page between comment lines; running again replaces them.{/if}</span>
    </div>
  {/if}
</div>

{#if addAt}
  <Modal title="Add a block" width={480} onclose={() => (addAt = null)}>
    <p class="cap">Run a request or flow. A form of what it needs is made for you, with what the blocks above leave filled in.</p>
    <TargetPicker {targets} focus onpick={(t) => void addStep(t)} label="Pick what the block runs" />
    {#snippet actions()}<Button variant="ghost" onclick={() => (addAt = null)}>Cancel</Button>{/snippet}
  </Modal>
{/if}

<style>
  .screen { position: absolute; inset: 0; display: flex; flex-direction: column; min-height: 0; container-type: inline-size; }
  .bar { flex: none; display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-2-5) var(--sp-5); border-bottom: 1px solid var(--line); flex-wrap: wrap; }
  .title { margin: 0; font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  .grow { flex: 1; min-width: 0; }
  .muted { color: var(--muted); }
  .count { font-size: var(--fs-sm); }
  .unsaved { font-size: var(--fs-sm); color: var(--accent); }
  .pad { padding: var(--sp-5); }
  /* Save and Discard arrive with the first edit: the row makes room instead of wrapping. Before: typing in an input
     added a second row, the page dropped, and a click on Run missed. */
  @container (min-width: 720px) {
    .bar { flex-wrap: nowrap; white-space: nowrap; }
    .title { min-width: 6ch; overflow: hidden; text-overflow: ellipsis; }
  }
  @container (max-width: 1100px) {
    .bar { gap: var(--sp-2); }
    .count { display: none; }
    /* Still said to a screen reader; on screen the Save button and the tab's dot say it. */
    .unsaved { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  }
  .page { flex: 1; min-height: 0; overflow: auto; padding: var(--sp-4) var(--sp-5) var(--sp-8); }
  .column { max-width: 56rem; margin: 0 auto; }
  .add { display: flex; align-items: center; gap: var(--sp-3); margin-top: var(--sp-3); }
  .note { font-size: var(--fs-sm); }
  .text { flex: 1; min-height: 0; display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3) var(--sp-5); }
  .text textarea { flex: 1; min-height: 12rem; resize: none; background: var(--bg); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-2-5); font: var(--fs-sm) var(--mono); }
  .text textarea:focus-visible { outline: 2px solid var(--accent); outline-offset: -1px; }
  .foot { flex: none; display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-1-5) var(--sp-5); border-top: 1px solid var(--line); font-size: var(--fs-sm); flex-wrap: wrap; }
  .cap { margin: 0 0 var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
</style>
