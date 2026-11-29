<script lang="ts">
  import Select from './Select.svelte'
  import Status from './Status.svelte'
  let showHops = $state(false)
  import { tick, untrack } from 'svelte'
  import { nodeUi, setNodeUi } from './lib/nodeui'
  import { errorText } from './lib/errors'
  import { RequestService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { RequestView } from './lib/types'
  import Parts from './Parts.svelte'
  import Icon from './Icon.svelte'
  import { flowEnd, groupPipeline } from './lib/pipelinegroups'
  import Problem from './Problem.svelte'
  import EmptyState from './EmptyState.svelte'
  import JsonNode from './JsonNode.svelte'
  import { childPath, matchPaths, stepMatch, MATCH_LIMIT } from './lib/jsonpath'
  import { isFindKey } from './lib/editorkeys'
  import { describeValue, valueAt, visiblePaths } from './lib/jsonvalue'
  import XmlNode from './XmlNode.svelte'
  import { multiStatus, parseXml, pathsOf } from './lib/xml'
  import MessageFeed from './MessageFeed.svelte'
  import { tookTone } from './lib/took'
  import { statusPill } from './lib/statustone'
  import ResultGrid from './ResultGrid.svelte'
  import Button from './Button.svelte'
  import Dropdown from './Dropdown.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'
  import { anchorAt, type MenuAt } from './lib/menuanchor'
  import Tabs, { type TabItem } from './Tabs.svelte'
  import { checkTally } from './lib/checks'
  import { bodyTextOf, tableToCsv } from './lib/bodycopy'
  import { bugReportNote } from './lib/bugreportcopy'
  import { diffNotes, diffSummary, kindMark, type ResponseDiff } from './lib/respdiff'
  import { copy } from './lib/clip'
  import { sendAnnouncement } from './lib/announce'
  import { ui } from './lib/ui.svelte'
  import { replaceExampleText } from './lib/pinexample'
  import { app } from './lib/app.svelte'
  import { mediaKinds, pickShape, shapeIsFormat } from './lib/bodyshape'
  import BodyMedia from './BodyMedia.svelte'

  let { view, onchecks }: { view: RequestView; /** Opens the request's Assert section. */ onchecks?: () => void } = $props()
  // What the pane was showing when the tab was left (lib/nodeui): switching to another tab and back remounts it.
  // Before: the response tab, the body format, the search, the picked node and the scroll all started over.
  const kept = untrack(() => nodeUi(view.node))
  let tab = $state<'received' | 'sent' | 'timing' | 'messages' | 'pipeline'>((kept.respTab || 'received') as 'received')
  const r = $derived(view.response)
  const tally = $derived(checkTally(r ?? undefined))
  const announced = $derived(sendAnnouncement(view.sending, r, view.sendError ?? ''))
  // How the body is shown. Until one is picked, a dataset's rows are read as a table and any other response as a tree.
  let chosenFormat = $state(kept.respFormat)
  // Rows need a result: a query that failed has none, so it falls back to the tree.
  const shape = $derived(pickShape(chosenFormat, { isDataset: view.kind === 'dataset', hasTable: !!r?.table, bodyKind: r?.bodyKind ?? '', hasHtml: !!r?.bodyHtml }))
  function pickFormat(f: string) {
    chosenFormat = f
    if (shapeIsFormat(f)) RequestService.SetFormat(view.node, f)
  }
  // Go ends the pipeline with the engine's own steps under a "Built in" heading (schema learning):
  // they run with every send, hooks or not, so they are drawn apart from the hooks.
  const builtInAt = $derived(view.pipeline.findIndex((p, i) => p.kind === 'section' && view.pipeline[i + 1]?.kind === 'builtin'))
  const ownRows = $derived(builtInAt < 0 ? view.pipeline : view.pipeline.slice(0, builtInAt))
  const builtInRows = $derived(builtInAt < 0 ? [] : view.pipeline.slice(builtInAt))
  // The Hooks tab's dot: how the last send's hooks went.
  const pipeTone = $derived.by(() => {
    const steps = ownRows.filter((p) => p.kind !== 'section')
    if (steps.some((p) => p.state === 'failed')) return 'bad'
    if (steps.some((p) => p.state === 'running')) return 'run'
    return steps.some((p) => p.state === 'passed') ? 'ok' : ''
  })
  const tabs = $derived<TabItem[]>([
    { id: 'received', label: 'Response' },
    { id: 'sent', label: 'Request sent' },
    ...(view.kind === 'async' || r?.messages.length ? [{ id: 'messages', label: 'Messages', count: r?.messages.length || undefined }] : []),
    ...(view.kind === 'http' ? [{ id: 'timing', label: 'Timing' }] : []),
    { id: 'pipeline', label: 'Hooks' },
  ])
  // The hook steps (the request itself is not one) and how they went.
  const hookSteps = $derived(view.pipeline.filter((p) => p.kind === 'node'))
  const hookPassed = $derived(hookSteps.filter((p) => p.state === 'passed').length)
  const hookFailed = $derived(hookSteps.filter((p) => p.state === 'failed').length)
  const hookWaiting = $derived(hookSteps.filter((p) => !['passed', 'failed', 'running'].includes(p.state)).length)
  // One line runs behind every tick, from the first to the last, so the steps read as one run across the cards.
  // It is measured, not computed from the CSS, because a step's height depends on how its text wraps.
  let cardsEl = $state<HTMLElement>()
  let flow = $state({ top: 0, height: 0, x: 0, ran: false })
  function measureFlow() {
    const ticks = cardsEl ? [...cardsEl.querySelectorAll<HTMLElement>('.tick')] : []
    if (!cardsEl || ticks.length < 2) return void (flow = { top: 0, height: 0, x: 0, ran: false })
    // After a send the line carries on only as far as the run did: to the step that failed, or the last that ran.
    // Steps after that never ran, so there is nothing to join them to. Before any send it shows the whole way.
    const states = ticks.map((t) => t.getAttribute('aria-label') ?? '')
    const { end, ran } = flowEnd(states)
    const box = cardsEl.getBoundingClientRect()
    const centre = (t: HTMLElement) => t.getBoundingClientRect().top + t.offsetHeight / 2 - box.top
    const first = ticks[0].getBoundingClientRect()
    const top = centre(ticks[0])
    flow = { top, height: centre(ticks[end]) - top, x: first.left + first.width / 2 - box.left, ran }
  }
  $effect(() => {
    void foldedCards
    void view.pipeline
    if (!cardsEl) return
    tick().then(measureFlow)
    const watch = new ResizeObserver(measureFlow)
    watch.observe(cardsEl)
    return () => watch.disconnect()
  })
  // Cards the owner has folded, by heading; every card starts open.
  let foldedCards = $state(new Set<string>())
  function toggleCard(key: string) {
    const next = new Set(foldedCards)
    if (!next.delete(key)) next.add(key)
    foldedCards = next
  }
  let query = $state(kept.respQuery)
  let picked = $state(kept.respPicked)
  $effect(() => setNodeUi(view.node, { respTab: tab, respFormat: chosenFormat, respQuery: query, respPicked: picked }))
  // Expand all and Collapse all remount the tree with every node open or shut; `epoch` is the key that does it.
  // The folds are kept with the rest (lib/nodeui) for the response they were made on, and come back with it.
  // Before: a tab switch folded every branch back to the first two levels.
  const keptFold = kept.respFold && kept.respFold.at === (untrack(() => r?.at) ?? '') ? kept.respFold : null
  let fold = $state<{ epoch: number; all: boolean | null }>({ epoch: 0, all: keptFold?.all ?? null })
  let folds = $state<Record<string, boolean>>({ ...(keptFold?.open ?? {}) })
  const saveFolds = () => setNodeUi(view.node, { respFold: { at: r?.at ?? '', all: fold.all, open: { ...$state.snapshot(folds) } } })
  const onfold = (path: string, open: boolean) => {
    folds[path] = open
    saveFolds()
  }
  function foldAll(all: boolean) {
    folds = {}
    fold = { epoch: fold.epoch + 1, all }
    saveFolds()
  }
  let hitAt = $state(-1)
  let bodyEl = $state<HTMLElement>()
  // The tree is scrolled back to where it was left, once, when it first draws.
  let scrolledBack = false
  $effect(() => {
    if (!bodyEl || scrolledBack) return
    scrolledBack = true
    const to = kept.respScroll
    if (to > 0) void tick().then(() => bodyEl && (bodyEl.scrollTop = to))
  })
  // The search is applied a moment after the last key, so typing in a big body does not scan it per letter.
  let appliedQuery = $state(kept.respQuery)
  $effect(() => {
    const q = query
    if (q === appliedQuery) return
    const t = setTimeout(() => (appliedQuery = q), q ? 200 : 0)
    return () => clearTimeout(t)
  })
  $effect(() => {
    appliedQuery // a new search starts again from the first match
    hitAt = -1
  })
  function goHit(back: boolean) {
    hitAt = stepMatch(hitAt, hits.length, back)
    if (hitAt < 0) return
    picked = hits[hitAt]
    const row = [...(bodyEl?.querySelectorAll<HTMLElement>('[data-path]') ?? [])].find((el) => el.dataset.path === picked)
    row?.scrollIntoView({ block: 'nearest' })
  }
  const tree = $derived(shape === 'tree' && r?.bodyJson !== undefined && r?.bodyJson !== null)
  const hits = $derived(tree && appliedQuery ? matchPaths(r?.bodyJson, appliedQuery) : [])
  // The rows a search keeps, worked out once for the tree instead of by every row.
  const visible = $derived(tree && appliedQuery ? visiblePaths(r?.bodyJson, appliedQuery, childPath) : null)
  // The picked value in full, with a JSON string laid out and a JWT read open.
  const pickedValue = $derived(tree && picked ? valueAt(r?.bodyJson, picked) : undefined)
  const valueView = $derived(pickedValue === undefined ? null : describeValue(pickedValue))
  const panelWanted = $derived(!!valueView && (valueView.long || !!valueView.pretty || !!valueView.jwt))
  // An XML answer (WebDAV's 207 Multi-Status among them) is read in the window; a body that is not well-formed stays text.
  const xml = $derived(r?.bodyXml ? parseXml(r.bodyXml) : null)
  const xmlRoot = $derived(xml && 'root' in xml ? xml.root : null)
  const xmlPaths = $derived(xmlRoot ? pathsOf(xmlRoot) : new Map())
  const entries = $derived(xmlRoot ? multiStatus(xmlRoot) : null)
  const xmlTree = $derived(shape === 'tree' && !!xmlRoot)
  const statusList = $derived(shape === 'status' && !!entries)
  const rowsShown = $derived(shape === 'rows' && !!r?.table)
  const previewShown = $derived(shape === 'preview' && !!r?.bodyHtml)
  const mediaShown = $derived(shape === 'media' && mediaKinds.includes(r?.bodyKind ?? ''))
  const bodyShown = $derived(tree || xmlTree || statusList || rowsShown || previewShown || mediaShown)
  // What the Response tab lists. The tree shows the body itself, and the Timing tab the timings, so neither
  // is listed again here.
  const received = $derived(
    (r?.received ?? []).filter((p) => !(bodyShown && p.kind === 'code') && !(r?.phases.length && p.heading === 'Timings')),
  )
  // The tree, the table and the multi-status list show only the body. The headers (Set-Cookie, Location, rate-limit
  // counts) are kept above it, collapsed, so they are one click away in every shape.
  const headerParts = $derived(bodyShown ? (r?.received ?? []).filter((p) => p.kind === 'table') : [])
  const emptyHint: Record<string, string> = {
    received: 'Send the request to see its response.',
    sent: 'Send the request to see exactly what went out.',
    timing: 'Send the request to see where the time went.',
    messages: 'Send to see the messages sent and received.',
  }

  // The arrow keys move through the tree's rows: Up and Down, Home and End, Right opens a row (or goes into it), Left
  // shuts it (or goes to the row that holds it). Before: the rows were buttons with no order of their own.
  function treeKey(e: KeyboardEvent) {
    const row = (e.target as HTMLElement).closest<HTMLElement>('[role="treeitem"]')
    if (!row || !bodyEl || e.altKey || e.ctrlKey || e.metaKey) return
    const rows = [...bodyEl.querySelectorAll<HTMLElement>('[role="treeitem"]')]
    const i = rows.indexOf(row)
    const go = (j: number) => {
      const to = rows[Math.max(0, Math.min(rows.length - 1, j))]
      to?.focus()
      to?.scrollIntoView({ block: 'nearest' })
      e.preventDefault()
    }
    const open = row.getAttribute('aria-expanded')
    const twist = () => {
      row.querySelector<HTMLButtonElement>('.twist')?.click()
      e.preventDefault()
    }
    switch (e.key) {
      case 'ArrowDown': return go(i + 1)
      case 'ArrowUp': return go(i - 1)
      case 'Home': return go(0)
      case 'End': return go(rows.length - 1)
      case 'ArrowRight':
        if (open === 'false') return twist()
        if (open === 'true') return go(i + 1)
        return
      case 'ArrowLeft': {
        if (open === 'true') return twist()
        const depth = Number(row.dataset.depth)
        for (let j = i - 1; j >= 0; j--) if (Number(rows[j].dataset.depth) < depth) return go(j)
      }
    }
  }
  // Ctrl+F in the response goes to its search box (it is the body's search, not the page's).
  let paneEl = $state<HTMLElement>()
  function findKey(e: KeyboardEvent) {
    if (!isFindKey(e) || !paneEl?.contains(document.activeElement)) return
    const box = paneEl.querySelector<HTMLInputElement>('input[type="search"]')
    if (!box) return
    e.preventDefault()
    box.focus()
    box.select()
  }
  function copyPath() {
    void copy(picked, picked)
  }

  function extract() {
    ui.prompt({
      title: 'Extract as variable',
      label: `Variable name for ${picked}`,
      initial: '',
      done: async (name) => {
        try {
          await RequestService.ExtractAsVariable(view.node, name, picked)
          ui.toast(`${name} is extracted from ${picked}; the request is saved.`)
        } catch (e) {
          ui.toast(errorText(e), 'error')
        }
      },
    })
  }

  function copyBody() {
    if (!r) return
    const text = bodyTextOf(r)
    if (!text) return void ui.toast('The response has no body to copy.')
    void copy(text, 'the body')
  }
  // How this response differs from the one sent before it; null until asked, and dropped when the request or its response changes.
  let compared = $state<ResponseDiff | null>(null)
  $effect(() => {
    void [view.node, r?.at]
    compared = null
  })
  async function comparePrevious(id = 0) {
    try {
      compared = (await (id ? RequestService.CompareWith(view.node, id) : RequestService.ComparePrevious(view.node))) as unknown as ResponseDiff
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  async function copyReport() {
    try {
      const report = await RequestService.BugReport(view.node)
      await copy(report.text, 'for a bug report', bugReportNote(report.masked))
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  function copyCsv() {
    if (!r?.table) return
    void copy(tableToCsv(r.table), `${r.table.rows.length} ${r.table.rows.length === 1 ? 'row' : 'rows'} as CSV`)
  }
  async function saveBody() {
    try {
      const file = (await RequestService.SaveBody(view.node)) as string
      if (file) ui.toast('Saved: ' + file)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  // The response picker: this request's sends of the session, with arrows to step through them.
  // Before: an earlier response could only be found through the footer's history.
  const exchanges = $derived(view.exchanges ?? [])
  const exchangeAt = $derived(exchanges.findIndex((e) => e.current))
  const MAX_COMPARE = 5
  const exchangeOptions = $derived(exchanges.map((e) => ({ value: String(e.id), label: e.label })))
  function showExchange(i: number) {
    const e = exchanges[i]
    if (!e) return
    if (i === 0) void RequestService.ShowLatest(view.node)
    else void RequestService.ShowExchange(view.node, e.id)
  }

  // The actions on the response, in one menu: the header keeps what is read at a glance.
  let actionsAt = $state<MenuAt | null>(null)
  const actionItems = $derived.by<MenuItem[]>(() => {
    if (!r) return []
    const items: MenuItem[] = [
      { label: 'Pin as example…', onselect: pin },
      { label: 'Save body…', onselect: saveBody },
      { label: 'Compare with previous', title: 'How this response differs from the one sent before it: status, headers and body', onselect: () => comparePrevious() },
      // Any other of the picker's sends, not only the one before: the label is the one the picker shows.
      ...exchanges.filter((e) => !e.current).slice(0, MAX_COMPARE).map((e) => ({ label: `Compare with ${e.label}`, title: 'How this response differs from that one', onselect: () => comparePrevious(e.id) })),
      { label: 'Copy for a bug report', title: 'The request and this response as Markdown, with credentials masked', onselect: copyReport },
    ]
    if (r.table) items.push({ label: 'Copy as CSV', onselect: copyCsv })
    return items
  })

  async function pin() {
    ui.prompt({
      title: 'Pin as example',
      label: 'Name (empty: the status code)',
      initial: '',
      warning: (await RequestService.PinWarning(view.node)) as string,
      done: async (name) => {
        const node = view.node
        const go = async () => {
          try {
            ui.toast('Pinned: ' + (await RequestService.PinExample(node, name)))
          } catch (e) {
            ui.toast(errorText(e), 'error')
          }
        }
        try {
          if (!(await RequestService.ExampleTaken(node, '', '', name))) return go()
        } catch (e) {
          return ui.toast(errorText(e), 'error')
        }
        const d = replaceExampleText(name, view.response?.status)
        ui.confirm(d.title, d.text, go, d.action)
      },
    })
  }
</script>

{#snippet formatPicker()}
  <Select size="sm" tone="raised" value={shape} onchange={(e) => pickFormat(e.currentTarget.value)} label="Body format">
    {#if r?.table}<option value="rows">Rows</option>{/if}
    {#if r?.bodyHtml}<option value="preview">Preview</option>{/if}
    {#if mediaKinds.includes(r?.bodyKind ?? '')}<option value="media">{r?.bodyKind === 'image' ? 'Image' : 'Binary'}</option>{/if}
    <option value="tree">Tree</option>
    {#if entries}<option value="status">Multi-status</option>{/if}
    <option value="json">JSON</option>
    <option value="text">Text</option>
    <option value="raw">Raw</option>
  </Select>
{/snippet}

{#snippet timeline(rows: typeof view.pipeline)}
  <div class="cards" bind:this={cardsEl} style:--flow-top={`${flow.top}px`} style:--flow-h={`${flow.height}px`} style:--flow-x={`${flow.x}px`}>
    {#if flow.height > 0}<span class="flow" class:ok={flow.ran} aria-hidden="true"></span>{/if}
    {#each groupPipeline(rows) as g (g.title + g.steps[0].title)}
      {@const key = g.title || g.steps[0].title}
      {@const folded = g.title !== '' && foldedCards.has(key)}
      <div class="hcard {g.tone}">
        {#if g.title}
          <button class="chead" aria-expanded={!folded} onclick={() => toggleCard(key)}>
            <span class="chev" class:shut={folded}><Icon name="chevd" size={14} /></span>
            <h5>{g.title}</h5>
            <span class="count">{g.steps.length} {g.steps.length === 1 ? 'step' : 'steps'}</span>
          </button>
        {/if}
        {#if !folded}
          <ol class="timeline">
            {#each g.steps as row}
              <li class="tl {row.state}" class:api={row.kind === 'api'} class:builtin={row.kind === 'builtin'}>
                <span class="tick" aria-label={row.state}>{#if row.state === 'passed'}✓{:else if row.state === 'failed'}✗{:else if row.state === 'running'}…{:else if row.state === 'not-run'}<Icon name="pause" size={10} />{:else}○{/if}</span>
                <div class="what">
                  <span class="st">{row.title}</span>{#if row.kind === 'builtin'}<span class="tag">built in</span>{/if}{#if row.kind === 'builtin' && row.state === 'not-run'}<span class="tag paused">paused</span>{/if}
                  <span class="muted">{row.kind === 'api' ? (row.method ?? '') + ' ' + (row.tip ?? '') : row.detail}</span>
                  {#if row.reason}<div class="err" class:off={row.state === 'not-run'}>{row.reason}</div>{/if}
                </div>
                {#if row.kind === 'builtin'}
                  <!-- The version's own schemas.infer: saved with the request, like its other settings. The icon is what a
                       press does: pause while it runs, play while it is paused. -->
                  {@const paused = row.state === 'not-run'}
                  <button class="switch" class:paused title={paused ? 'Turn on for this request' : 'Turn off for this request'} aria-label={paused ? 'Turn on for this request' : 'Turn off for this request'} onclick={() => RequestService.SetSchemasInfer(view.node, paused)}>
                    <Icon name={paused ? 'play' : 'pause'} size={13} />
                  </button>
                {:else if row.ms}<span class="pms">{row.ms.toFixed(0)} ms</span>{/if}
              </li>
            {/each}
          </ol>
        {/if}
      </div>
    {/each}
  </div>
{/snippet}

<svelte:window onkeydown={findKey} />

<section aria-busy={view.sending} tabindex="-1" bind:this={paneEl}>
  <div class="sr" role="status" aria-live="polite">{announced}</div>
  <div class="bar">
    <Tabs label="Response" bare items={tabs} active={tab} onpick={(id) => (tab = id as typeof tab)}>
      {#snippet after(t)}
        <!-- Every tab is there before a send, as httpie has it: each says "Not sent" until there is something to show. -->
        {#if t.id === 'received'}
          {#if r}{@const pill = statusPill(r.code, r.passed)}<Status tone={pill.tone}>{pill.text}</Status>{:else if view.sending}<b class="tone">…</b>{/if}
        {:else if t.id === 'pipeline' && pipeTone}<b class="tone {pipeTone}">●</b>{/if}
      {/snippet}
    </Tabs>
  </div>
  {#if tab === 'received' && headerParts.length}<div class="facts"><Parts parts={headerParts} /></div>{/if}
  {#if tab === 'pipeline'}
    <div class="body col">
      {#if hookSteps.length}
        <p class="sum">
          {hookSteps.length} {hookSteps.length === 1 ? 'hook' : 'hooks'}
          {#if hookPassed}<span class="okc">✓ {hookPassed}</span>{/if}
          {#if hookFailed}<span class="badc">✗ {hookFailed}</span>{/if}
          {#if hookWaiting}<span class="muted">○ {hookWaiting} not run</span>{/if}
        </p>
      {/if}
      {#if hookSteps.length}
        <!-- One run, in the order the engine takes it: the built-in steps come after the post-hooks. -->
        {@render timeline([...ownRows, ...builtInRows])}
        <span class="edit"><Button small onclick={() => app.openHooks(view.node, view.name)}>Edit this request's hooks…</Button></span>
      {:else}
        <EmptyState icon="hooks" title="No hooks" hint="Hooks run steps before this request and after its response." compact>
          <Button onclick={() => app.openHooks(view.node, view.name)}>Add hooks…</Button>
        </EmptyState>
        {#if builtInRows.length}<div class="builtins">{@render timeline(builtInRows)}</div>{/if}
      {/if}
    </div>
  {:else if view.sending}
    <p class="muted">Sending…</p>
    {#if view.live.length}<MessageFeed messages={view.live} live />{/if}
  {:else if !r && view.sendError}
    <p class="err sel"><Problem text={view.sendError} /></p>
  {:else if !r}
    <EmptyState icon="notsent" title="Not sent" hint={emptyHint[tab] ?? emptyHint.received} />
  {:else}
    <!-- A send that did not produce a response says so above the one from before, which is dimmed and dated.
         Before: the old response and its green pill stayed as they were, and the reason was a small muted line
         that was not shown at all when the old response had notes of its own. -->
    {#if view.sendError}
      <div class="refused" role="alert">
        <p class="err sel"><strong>The last send failed.</strong> <Problem text={view.sendError} /></p>
        <p class="muted">Below is the previous response{r.at ? `, from ${r.at}` : ''}.</p>
      </div>
    {/if}
    <div class="prev" class:stale={!!view.sendError}>
    {#if r.diags.length}
      <details class="note" open={r.diags.length < 4}>
        <summary>{r.diags.length} {r.diags.length === 1 ? 'note' : 'notes'} on this response</summary>
        {#each r.diags as d}<p class="diag"><Problem text={d} /></p>{/each}
      </details>
    {/if}
    {#if r.bodyNote}
      <p class="note-large" role="note">{r.bodyNote}</p>
    {/if}
    {#if view.showingHistory}
      <p class="hist">An earlier response. <Button small onclick={() => RequestService.ShowLatest(view.node)}>Back to the latest</Button></p>
    {/if}
    <header>
      {#if exchanges.length > 1}
        <span class="picker" role="group" aria-label="Responses of this request">
          <Button small variant="ghost" aria-label="Older response" title="Older response" disabled={exchangeAt < 0 || exchangeAt >= exchanges.length - 1} onclick={() => showExchange(exchangeAt + 1)}>←</Button>
          <Dropdown title="Pick one of the last sends of this request" options={exchangeOptions} value={String(exchanges[Math.max(exchangeAt, 0)]?.id)} onpick={(id) => showExchange(exchanges.findIndex((e) => String(e.id) === id))} />
          <Button small variant="ghost" aria-label="Newer response" title="Newer response" disabled={exchangeAt <= 0} onclick={() => showExchange(exchangeAt - 1)}>→</Button>
        </span>
      {/if}
      <span class="title" class:ok={r.passed} class:bad={!r.passed}>{r.title}</span>
      {#if r.took}<span class="meta {tookTone(r.took)}" title="Time the send took">{r.took}</span>{/if}
      {#if r.size}<span class="meta" title="Size of the response body">{r.size}</span>{/if}
      {#if tally}
        {#if onchecks}<Button small variant="ghost" title="How many of this request's checks passed: open them" onclick={onchecks}><span class="tally" class:ok={tally.ok} class:bad={!tally.ok}>{tally.ok ? '✓' : '✗'} {tally.text}</span></Button>
        {:else}<span class="meta tally" class:ok={tally.ok} class:bad={!tally.ok}>{tally.ok ? '✓' : '✗'} {tally.text}</span>{/if}
      {/if}
      {#if r.facts}
        {#if r.hops.length}<Button small variant="ghost" aria-expanded={showHops} title="The redirects this response passed through" onclick={() => (showHops = !showHops)}>{r.facts} <Icon name={showHops ? 'chevd' : 'chevr'} size={12} /></Button>
        {:else}<span class="meta" title="How the response came">{r.facts}</span>{/if}
      {/if}
      <span class="muted">{r.at}</span>
      {#if tab === 'received'}
        <span class="grow"></span>
        <Button small variant="ghost" onclick={copyBody}>Copy body</Button>
        <Button small aria-haspopup="menu" aria-expanded={!!actionsAt} onclick={(e) => (actionsAt = actionsAt ? null : anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { end: true }))}>Actions <Icon name="chevd" size={12} /></Button>
        {#if actionsAt}<Menu at={actionsAt} minWidth={190} label="Actions on this response" items={actionItems} onclose={() => (actionsAt = null)} />{/if}
      {/if}
    </header>
    {#if compared}
      <section class="compare" aria-label="Comparison with the previous response">
        <div class="cmphead">
          <strong>{compared.older} → {compared.newer}</strong>
          <span>{diffSummary(compared)}</span>
          <span class="grow"></span>
          <Button small variant="ghost" onclick={() => (compared = null)}>Close</Button>
        </div>
        {#if compared.headers.length}
          <h5>Headers</h5>
          <ul>{#each compared.headers as c}<li class={c.kind}><span class="mark" aria-hidden="true">{kindMark(c.kind)}</span><code>{c.path}</code> {#if c.old}<span class="old">{c.old}</span>{/if}{#if c.old && c.new} → {/if}{#if c.new}<span class="new">{c.new}</span>{/if}</li>{/each}</ul>
        {/if}
        {#if compared.body.length}
          <h5>Body</h5>
          <ul>{#each compared.body as c}<li class={c.kind}><span class="mark" aria-hidden="true">{kindMark(c.kind)}</span><code>{c.path}</code> {#if c.old}<span class="old">{c.old}</span>{/if}{#if c.old && c.new} → {/if}{#if c.new}<span class="new">{c.new}</span>{/if}</li>{/each}</ul>
        {/if}
        {#each diffNotes(compared) as note}<p class="muted">{note}</p>{/each}
      </section>
    {/if}
    {#if showHops && r.hops.length}<ol class="hops" aria-label="Redirects">{#each r.hops as h (h)}<li>{h}</li>{/each}</ol>{/if}
    {#if tab === 'received' && !tree && !xmlTree}<div class="bodybar">{@render formatPicker()}</div>{/if}
    {#if tab === 'timing' && !r.phases.length}
      <EmptyState icon="clock" title="No timings" hint="This send did not record where its time went." />
    {:else if tab === 'messages' && !r.messages.length}
      <EmptyState icon="stream" title="No messages" hint="Nothing was sent or received." />
    {:else if tab === 'timing'}
      {@const end = Math.max(...r.phases.map((p) => p.startMs + p.ms))}
      {@const total = Math.max(end, 1)}
      <div class="body">
        {#each r.phases as p}
          <div class="phase"><span class="pname">{p.name}</span>
            <div class="track"><div class="bar2" style:margin-left={`${(p.startMs / total) * 100}%`} style:width={`${Math.max((p.ms / total) * 100, 0.8)}%`}></div></div>
            <span class="pms">{p.ms.toFixed(1)} ms</span></div>
        {/each}
        <!-- The whole send: where the last phase ends, which also counts any gaps between phases. -->
        <div class="phase total"><span class="pname">Total</span><span></span><span class="pms">{end.toFixed(1)} ms</span></div>
      </div>
    {:else if tab === 'messages'}
      <div class="body"><MessageFeed messages={r.messages} /></div>
    {:else if tab === 'received' && rowsShown && r.table}
      <div class="body">
        <ResultGrid table={r.table} />
      </div>
    {:else if tab === 'received' && previewShown}
      <!-- A page from a server: sandbox="" turns off scripts, forms, popups and same-origin access. -->
      <iframe class="preview" title="Preview of the response page" sandbox="" srcdoc={r.bodyHtml}></iframe>
    {:else if tab === 'received' && mediaShown}
      <div class="body"><BodyMedia {r} onsave={saveBody} /></div>
    {:else if tab === 'received' && tree}
      <div class="treebar">
        {@render formatPicker()}
        <input type="search" placeholder="Search the body" bind:value={query} spellcheck="false" onkeydown={(e) => e.key === 'Enter' && goHit(e.shiftKey)} />
        {#if query}
          <span class="muted hitcount" role="status">{hits.length ? `${hitAt >= 0 ? hitAt + 1 + ' of ' : ''}${hits.length}${hits.length >= MATCH_LIMIT ? '+' : ''}` : 'No matches'}</span>
          <Button small variant="ghost" disabled={!hits.length} title="Previous match (Shift+Enter)" onclick={() => goHit(true)}>↑</Button>
          <Button small variant="ghost" disabled={!hits.length} title="Next match (Enter)" onclick={() => goHit(false)}>↓</Button>
        {:else}
          <Button small variant="ghost" onclick={() => foldAll(true)}>Expand all</Button>
          <Button small variant="ghost" onclick={() => foldAll(false)}>Collapse all</Button>
        {/if}
        {#if picked}
          <code class="path">{picked}</code>
          <Button small onclick={copyPath}>Copy path</Button>
          {#if pickedValue !== undefined}<Button small onclick={() => void copy(describeValue(pickedValue).text, 'the value')}>Copy value</Button>{/if}
          <Button small onclick={extract}>Extract as variable…</Button>
        {/if}
      </div>
      <div class="body mono" role="tree" aria-label="Response body" tabindex="-1" bind:this={bodyEl} onkeydown={treeKey} onscroll={(e) => setNodeUi(view.node, { respScroll: e.currentTarget.scrollTop })}>
        {#key fold.epoch}
          <JsonNode value={r.bodyJson} name="$" path="$" selected={picked} query={appliedQuery} {visible} onpick={(p) => (picked = p)} all={fold.all} {folds} {onfold} />
        {/key}
      </div>
      {#if valueView && panelWanted}
        <section class="valuepanel" aria-label="The picked value">
          <header>
            <code class="path">{picked}</code>
            <Button small variant="ghost" onclick={() => void copy(valueView.text, 'the value')}>Copy value</Button>
            {#if valueView.pretty}<Button small variant="ghost" onclick={() => void copy(valueView.pretty, 'the value, laid out')}>Copy laid out</Button>{/if}
          </header>
          {#if valueView.jwt}
            <p class="muted">A JSON Web Token, read open. Its signature is not checked here.</p>
            <pre class="vtext">{JSON.stringify(valueView.jwt.header, null, 2)}</pre>
            <pre class="vtext">{JSON.stringify(valueView.jwt.payload, null, 2)}</pre>
          {:else}
            <pre class="vtext">{valueView.pretty || valueView.text}</pre>
          {/if}
        </section>
      {/if}
    {:else if tab === 'received' && xmlTree && xmlRoot}
      <div class="treebar">
        {@render formatPicker()}
        <input type="search" placeholder="Search the body" bind:value={query} spellcheck="false" />
        {#if picked}
          <code class="path">{picked}</code>
          <Button small onclick={copyPath}>Copy path</Button>
          <Button small onclick={extract}>Extract as variable…</Button>
        {/if}
      </div>
      <div class="body mono">
        <XmlNode el={xmlRoot} paths={xmlPaths} selected={picked} {query} onpick={(p) => (picked = p)} />
      </div>
    {:else if tab === 'received' && statusList && entries}
      <div class="body">
        <p class="muted">{entries.length} {entries.length === 1 ? 'resource' : 'resources'} in the answer</p>
        {#each entries as e}
          <div class="ms">
            <div class="mshead"><code class="mshref">{e.href}</code>{#if e.status}<span class="mstat bad">{e.status}</span>{/if}</div>
            {#each e.props as p}
              <div class="msprop"><span class="mskey">{p.name}</span><span class="msval">{p.value || '—'}</span><span class="mstat" class:bad={!p.status.includes(' 2')}>{p.status}</span></div>
            {/each}
          </div>
        {/each}
      </div>
    {:else}
      <div class="body">
        <Parts parts={tab === 'received' ? received : r.sent} />
      </div>
    {/if}
    </div>
  {/if}
</section>

<style>
  .note-large { margin: 0 0 var(--sp-2); padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--warn-t); color: var(--warn); font-size: var(--fs-sm); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  section { position: relative; display: flex; flex-direction: column; min-height: 0; height: 100%; padding: 12px; gap: 8px; }
  header { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; }
  .grow { flex: 1; }
  .valuepanel { flex: none; max-height: 40%; overflow: auto; border-top: 1px solid var(--line); padding-top: 6px; }
  .valuepanel header { display: flex; align-items: center; gap: 6px; }
  .vtext { margin: 4px 0; white-space: pre-wrap; overflow-wrap: anywhere; font: var(--fs-sm)/1.5 var(--mono); -webkit-user-select: text; user-select: text; }
  .picker { display: inline-flex; align-items: center; gap: 2px; }
  .bodybar { flex: none; display: flex; align-items: center; gap: 6px; }
  .preview { flex: 1; min-height: 0; width: 100%; border: 1px solid var(--line); border-radius: var(--r-md); color-scheme: light; background: Canvas; }
  /* Time and size beside the title, as quiet chips: the figures people look for first. */
  .tally.ok { color: var(--ok); }
  .tally.bad { color: var(--fail); }
  .meta.slow { background: var(--warn-t); color: var(--warn); }
  .meta.verySlow { background: var(--fail-t); color: var(--fail); }
  .meta { padding: 1px 8px; border-radius: var(--r-pill); background: var(--tint-hover); color: var(--text); font: 600 var(--fs-xs)/16px var(--mono); font-variant-numeric: tabular-nums; }
  .title { font-weight: 600; }
  .ok { color: var(--ok); }
  .bad { color: var(--fail); }
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
  .hops { margin: 0 0 var(--sp-2); padding-left: var(--sp-6); color: var(--muted); font: var(--fs-sm) var(--mono); }
  .err { color: var(--fail); margin: 0; }
  .refused { flex: none; display: flex; flex-direction: column; gap: 2px; padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--fail-t); border: 1px solid color-mix(in srgb, var(--fail) 45%, var(--line)); -webkit-user-select: text; user-select: text; }
  .refused .err { white-space: pre-wrap; }
  /* Without a failed send the wrapper takes no part in the layout; with one it keeps the pane's column and fades. */
  .prev { display: contents; }
  .prev.stale { display: flex; flex-direction: column; flex: 1; min-height: 0; gap: 8px; opacity: 0.55; }
  .sel, .diag { -webkit-user-select: text; user-select: text; }
  .facts { flex: none; max-height: 30%; overflow: auto; }
  .note { font-size: var(--fs-sm); max-height: 30%; overflow: auto; }
  .note summary { color: var(--muted); cursor: default; }
  .note .err { white-space: pre-wrap; }
  /* Flush with the pane's top, as tall as the request's tab bar beside it, so the two line up. */
  .bar { display: flex; align-items: flex-end; height: var(--tabbar-h); box-sizing: border-box; margin: -12px -12px 0; padding: 0 8px; border-bottom: 1px solid var(--line); flex: none; }
  .tone { font-size: var(--fs-xs); }
  .tone.run { color: var(--accent); }
  .body { flex: 1; min-height: 0; overflow: auto; }
  .col { display: flex; flex-direction: column; }
  .col .edit { align-self: flex-start; }
  .mono { font: var(--fs-sm)/1.6 ui-monospace, Menlo, monospace; -webkit-user-select: text; user-select: text; }
  .ms { border-left: 2px solid var(--line); padding: 2px 10px; margin: 6px 0; }
  .mshead { display: flex; gap: 10px; align-items: baseline; flex-wrap: wrap; }
  .mshref { font: 600 var(--fs-sm) var(--mono); }
  .msprop { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 10px; font-size: var(--fs-sm); padding: 2px 0; }
  .mskey { color: var(--accent); font-family: var(--mono); flex: none; }
  .msval { flex: 1 0 100%; order: 3; font-family: var(--mono); overflow-wrap: anywhere; color: var(--text); }
  .mstat { color: var(--muted); font-size: var(--fs-xs); margin-left: auto; text-align: right; }
  .mstat.bad { color: var(--fail); }
  .treebar { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .treebar input { flex: 1; min-width: 120px; padding: 3px 8px; }
  .hitcount { font-size: var(--fs-xs); white-space: nowrap; }
  .path { color: var(--muted); font: var(--fs-xs) var(--mono); }
  .phase { display: grid; grid-template-columns: 80px 1fr 70px; gap: 8px; align-items: center; margin: 6px 0; font-size: var(--fs-sm); }
  .track { background: var(--bg); border-radius: var(--r-sm); height: 10px; }
  .bar2 { background: var(--accent); height: 10px; border-radius: var(--r-sm); }
  .pname { color: var(--muted); }
  .total { border-top: 1px solid var(--line); padding-top: 6px; }
  .total .pname, .total .pms { color: var(--text); font-weight: 600; }
  .pms { color: var(--muted); text-align: right; font: var(--fs-xs) var(--mono); }
  .sum { margin: 0 0 8px; font-size: var(--fs-sm); color: var(--muted); display: flex; gap: 10px; }
  .okc { color: var(--ok); font-weight: 600; }
  .badc { color: var(--fail); font-weight: 600; }
  /* The hooks as cards, one per heading: a tick for each step on a line that joins the steps of that card only. */
  .cards { position: relative; display: flex; flex-direction: column; gap: 8px; }
  /* The run's line: centred on the ticks (measured), over the card backgrounds and the headings, and under
     the ticks. */
  .flow { position: absolute; left: calc(var(--flow-x) - 1px); top: var(--flow-top); height: var(--flow-h); width: 2px; background: var(--line); pointer-events: none; }
  .flow.ok { background: var(--ok); }
  .hcard { border: 1px solid var(--line); border-radius: var(--r-lg, 10px); background: var(--panel); overflow: hidden; }
  .hcard.passed { border-color: color-mix(in srgb, var(--ok) 35%, var(--line)); background: color-mix(in srgb, var(--ok) 6%, var(--panel)); }
  .hcard.failed { border-color: color-mix(in srgb, var(--fail) 45%, var(--line)); background: color-mix(in srgb, var(--fail) 7%, var(--panel)); }
  .hcard.off { border-style: dashed; border-color: color-mix(in srgb, var(--warn) 45%, var(--line)); background: color-mix(in srgb, var(--warn) 6%, var(--panel)); }
  .chead { all: unset; box-sizing: border-box; width: 100%; display: flex; align-items: center; gap: 8px; padding: 6px 10px; cursor: pointer; background: color-mix(in srgb, var(--text) 5%, var(--panel)); border-bottom: 1px solid var(--line); }
  .chead:hover { background: var(--tint-hover); }
  .chead:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .chead h5 { margin: 0; }
  .chev { display: grid; color: var(--muted); transition: transform 0.12s; }
  .chev.shut { transform: rotate(-90deg); }
  .hcard .count { margin-left: auto; font-size: var(--fs-xs); color: var(--muted); padding: 0 8px; border-radius: var(--r-pill); background: color-mix(in srgb, var(--text) 7%, transparent); }
  .timeline { list-style: none; margin: 0; padding: 6px 10px; }
  .tl { position: relative; display: flex; align-items: flex-start; gap: 10px; padding: 4px 0 8px; font-size: var(--fs-sm); }
  .timeline > li:last-child { padding-bottom: 4px; }
  .tick { flex: none; width: 20px; height: 20px; border-radius: 50%; display: grid; place-items: center; font-size: var(--fs-xs); font-weight: 700; color: var(--muted); border: 2px solid var(--line); background: var(--bg); position: relative; z-index: 2; }
  .tl.passed .tick { color: var(--on-accent); background: var(--ok); border-color: var(--ok); }
  .tl.failed .tick { color: var(--on-accent); background: var(--fail); border-color: var(--fail); }
  .tl.running .tick { color: var(--accent); border-color: var(--accent); }
  .tl.not-run .tick { color: var(--warn); border-color: var(--warn); }
  .tl.api .tick { border-radius: var(--r-md); }
  .tl.api .st { color: var(--accent); }
  .what { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; gap: 2px 8px; align-items: baseline; padding-top: 2px; }
  .st { font-weight: 600; }
  .what .err { flex-basis: 100%; }
  .edit { margin-top: 12px; }
  .builtins { margin-top: 16px; }
  .tl.builtin .tick { border-style: dashed; }
  .tag.paused { color: var(--warn); border-color: color-mix(in srgb, var(--warn) 50%, var(--line)); }
  .tag { font-size: var(--fs-xs); color: var(--muted); border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 6px; }
  .err.off { color: var(--muted); }
  /* Press to pause the step, or to start it again: in the colour the debugger uses for a pause. */
  .switch { flex: none; display: grid; place-items: center; width: var(--ctl-h-sm, 24px); height: var(--ctl-h-sm, 24px); border: 0; border-radius: var(--r-md); background: var(--raised); color: var(--muted); box-shadow: inset 0 0 0 1px var(--line); cursor: pointer; }
  .switch:hover { color: var(--text); }
  .switch.paused { color: var(--warn); background: var(--warn-t); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--warn) 50%, var(--line)); }
  .compare { margin: 4px 0; padding: 6px 10px; border: 1px solid var(--line); border-radius: var(--r-md); background: var(--panel); font-size: var(--fs-sm); max-height: 40%; overflow: auto; }
  .cmphead { display: flex; align-items: center; gap: 10px; }
  .compare h5 { margin: 8px 0 2px; }
  .compare ul { list-style: none; margin: 0; padding: 0; }
  .compare li { padding: 1px 0; overflow-wrap: anywhere; }
  .compare .mark { display: inline-block; width: 1.2em; font-weight: 600; }
  .compare .added .mark, .compare .added .new { color: var(--ok); }
  .compare .removed .mark, .compare .removed .old { color: var(--fail); }
  .compare .changed .mark { color: var(--warn); }
  .hist { margin: 0; padding: 4px 8px; font-size: var(--fs-sm); background: color-mix(in srgb, var(--accent) 14%, transparent); border-radius: var(--r-md); }
  h5 { margin: 8px 0 2px; color: var(--muted); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: 0.05em; }
  .diag { color: var(--fail); font-size: var(--fs-sm); margin: 2px 0; }
</style>
