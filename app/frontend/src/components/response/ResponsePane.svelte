<script lang="ts">
  import Status from '../display/Status.svelte'
  import CountUp from '../display/CountUp.svelte'
  import Mark from '../display/Mark.svelte'
  import Code from '../code/Code.svelte'
  import { checksFigure, headlineOf, extractedFigure } from '$lib/response/headline'
  import { kindOf, phaseTime, phaseWord, timingSegments } from '$lib/response/timingbar'
  import { statusMeaning } from '$lib/response/statusmeaning'
  import Popover from '../ui/Popover.svelte'
  let showHops = $state(false)
  import { tick, untrack } from 'svelte'
  import { nodeUi, setNodeUi } from '$lib/app/nodeui'
  import { errorText } from '$lib/app/errors'
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { RequestView } from '$lib/app/types'
  import Parts from './Parts.svelte'
  import SentView from './SentView.svelte'
  import NetworkView from './NetworkView.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Icon from '../display/Icon.svelte'
  import { flowFill, groupPipeline } from '$lib/request/pipelinegroups'
  import Problem from '../display/Problem.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Skeleton from '../display/Skeleton.svelte'
  import JsonNode from '../code/JsonNode.svelte'
  import { isSmallBody } from '$lib/response/smallbody'
  import { childPath, matchPaths, stepMatch, MATCH_LIMIT } from '$lib/response/jsonpath'
  import { findText } from '$lib/response/textsearch'
  import { isFindKey } from '$lib/keys/editorkeys'
  import { describeValue, valueAt, visiblePaths } from '$lib/response/jsonvalue'
  import XmlNode from '../code/XmlNode.svelte'
  import { multiStatus, parseXml, pathsOf } from '$lib/code/xml'
  import MessageFeed from './MessageFeed.svelte'
  import { tookTone } from '$lib/response/took'
  import { statusPill } from '$lib/response/statustone'
  import ResultGrid from './ResultGrid.svelte'
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import Tabs, { type TabItem } from '../ui/Tabs.svelte'
  import { checkTally } from '$lib/checks/checks'
  import { bodyTextOf, tableToCsv } from '$lib/response/bodycopy'
  import { bugReportNote } from '$lib/app/bugreportcopy'
  import { diffNotes, diffSummary, kindMark, type ResponseDiff } from '$lib/response/respdiff'
  import { copy } from '$lib/ui/clip'
  import { sendAnnouncement } from '$lib/app/announce'
  import { SEND_FAILED } from '$lib/response/whyfailed'
  import { bannerOver } from '$lib/request/sendbanner'
    import ConnectionFailed from './ConnectionFailed.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { replaceExampleText } from '$lib/request/pinexample'
  import { app } from '$lib/app/app.svelte'
  import { responseTabTone } from '$lib/response/tabtones'
  import { mediaKinds, pickShape, shapeIsFormat } from '$lib/response/bodyshape'
  import BodyMedia from './BodyMedia.svelte'
  import DiagnosisCard from './DiagnosisCard.svelte'
  import ConformanceNotes from './ConformanceNotes.svelte'
  import PickBar from './PickBar.svelte'
  import { markValueHintSeen, valueHint } from '$lib/request/valuehint.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import { baselineChoices, baselineName, isAnswered, isBaselineCode, pickBaseline } from '$lib/response/baseline'
  import { isPhase, phaseWords } from '$lib/request/sendline'
  import { buildMarks, changedPaths, changeSummary, moreNote, isSame, shortSummary } from '$lib/response/diffmarks'
  import { changed, dwell, folding, row as slideRow, tokenMs } from '$lib/ui/motion'
  import { readsBelow as readsInside, readsByPath } from '$lib/response/readmarks'
  import { resultTry } from '$lib/response/resulttry.svelte'
  import { resultsChip } from '$lib/response/resultlane'
  import { footerDock, openFooterTab, toggleFooterTab, showResultsSection } from '$lib/footer/footerdock.svelte'
  import { diffView, setDiffView } from '$lib/response/diffview.svelte'
  import { ignoredFor, ignoreField, stopIgnoring, stopIgnoringAll } from '$lib/response/ignored.svelte'

  let {
    view,
    onchecks,
    onresend,
    onfield,
    onshowfield,
    readonly = false,
  }: {
    view: RequestView
    /** Opens the request's Assert section. */
    onchecks?: () => void
    /** Sends the request again, as its Send button does (the "Why it failed" card's fixes end with it). */
    onresend?: () => void
    /** The card's field under the pointer, by its place in the diagnosis (-1 for none): the body editor lights its line. */
    onfield?: (index: number) => void
    /** Shows a rejected field in the request's body. */
    onshowfield?: (index: number) => void
    /**
     * The response of a call a run made, not of an open request (the Run window shows each request it sent this way): it is
     * read, copied and searched like any other, but nothing here acts on a request, so there are no hooks, no pinning, no
     * comparing, no extracting and no checks to add.
     */
    readonly?: boolean
  } = $props()
  // What the pane was showing when the tab was left (lib/app/nodeui): switching to another tab and back remounts it.
  // Before: the response tab, the body format, the search, the picked node and the scroll all started over.
  const kept = untrack(() => nodeUi(view.node))
  // The hook steps (the request itself is not one) and how they went.
  // Go counts them and picks the Hooks tab's dot (vm.SummariseHooks).
  const hookSteps = $derived(view.pipeline.filter((p) => p.kind === 'node'))
  const hookPassed = $derived(view.hooks.passed)
  const hookFailed = $derived(view.hooks.failed)
  type RespTab = 'received' | 'sent' | 'timing' | 'network' | 'messages' | 'pipeline'
  let pickedTab = $state<RespTab>((kept.respTab || 'received') as RespTab)
  // Simple has the response, the request sent and, when a send went wrong in a hook, the hooks: the other tabs are not drawn at all.
  const tab = $derived<RespTab>(readonly && pickedTab === 'pipeline' ? 'received' : app.advanced || pickedTab === 'received' || pickedTab === 'sent' || pickedTab === 'messages' || (pickedTab === 'pipeline' && hookFailed > 0) ? pickedTab : 'received')
  let section = $state(kept.respSection)
  let headerQuery = $state('')
  const r = $derived(view.response)
  // The bar of where the time went, and the popover of how the response came that opens from the compression's button.
  const timing = $derived(timingSegments(r?.phases ?? []))
  let detailAt = $state<MenuAt | null>(null)
  let timingAt = $state<MenuAt | null>(null)
  let netAt = $state<MenuAt | null>(null)
  // Go replaces the whole view on every update, so an effect that reads `view.node` runs each time. This does not.
  // Before: one send compared the response with the earlier one about eight times, megabytes each time.
  const nodeId = $derived(view.node)
  const tally = $derived(checkTally(r ?? undefined))
  // A send that did not go through: its reason, unless the "Why it failed" card is showing and says it already. It
  // speaks of "the previous response" only when an older response is really shown under it (Go says so: `older`).
  const banner = $derived(bannerOver(view.sendError, tab === 'received' && !!r?.diagnosis, r))
  const previous = $derived(!!r?.showsPrevious)
  // A send that failed and left nothing of an answer shows why, and none of the empty result card, timings or toolbar.
  const noReply = $derived(!!r?.noReply)
  // The connection test of a message, database, file, HTTP or gRPC request, when it failed: the whole reason.
  const testFailed = $derived(view.connection?.failed ? view.connection : null)
  const announced = $derived(sendAnnouncement(view.sending, r, view.sendError ?? ''))
  // How the body is shown. Until one is picked, a dataset's rows are read as a table, a small JSON body as text and any
  // other response as a tree.
  let chosenFormat = $state(kept.respFormat)
  const smallBody = $derived(isSmallBody(r?.bodyJson))
  // Rows need a result: a query that failed has none, so it falls back to the tree.
  const wanted = $derived(pickShape(chosenFormat, { isDataset: view.kind === 'dataset', hasTable: !!r?.table, bodyKind: r?.bodyKind ?? '', hasHtml: !!r?.bodyHtml, smallJson: smallBody && !diffView.on }))
  const jsonBody = $derived(r?.bodyJson !== undefined && r?.bodyJson !== null)
  // The pretty text is what Go laid out, so a big number keeps every digit.
  const codePart = $derived(r?.received.find((p) => p.kind === 'code'))
  const prettyText = $derived(codePart?.code)
  function pickFormat(f: string) {
    chosenFormat = f
    if (shapeIsFormat(f) && !readonly) RequestService.SetFormat(view.node, f)
  }
  // Go ends the pipeline with the engine's own steps under a "Built in" heading (schema learning):
  // they run with every send, hooks or not, so they are drawn apart from the hooks.
  const builtInAt = $derived(view.hooks.builtInAt)
  const ownRows = $derived(builtInAt < 0 ? view.pipeline : view.pipeline.slice(0, builtInAt))
  const builtInRows = $derived(builtInAt < 0 ? [] : view.pipeline.slice(builtInAt))
  // The Hooks tab's dot: how the last send's hooks went.
  const pipeTone = $derived(view.hooks.tone)
  const tabs = $derived<TabItem[]>([
    { id: 'received', label: 'Response' },
    { id: 'sent', label: 'Request sent' },
    ...(view.showsMessages ? [{ id: 'messages', label: 'Messages', count: r?.messages.length || undefined }] : []),
    ...(app.advanced && view.kind === 'http' ? [{ id: 'timing', label: 'Timing' }] : []),
    ...(app.advanced ? [{ id: 'network', label: 'Network' }] : []),
    ...(!readonly && (app.advanced || hookFailed > 0) ? [{ id: 'pipeline', label: 'Hooks' }] : []),
  ])
  // Each tab has a colour (lib/response/tabtones.ts), shown as the line under it only while it is open, as the request's sections do. Before, every tab
  // showed its colour at once, and a row of coloured lines beside the answer pulled the eye away from it.
  const toned = $derived(tabs.map((t) => ({ ...t, color: responseTabTone(t.id) })))
  // The hook steps (the request itself is not one) and how they went.
  const hookWaiting = $derived(view.hooks.waiting)
  // One line runs behind every tick, from the first to the last, so the steps read as one run across the cards.
  // It is measured, not computed from the CSS, because a step's height depends on how its text wraps.
  let cardsEl = $state<HTMLElement>()
  let flow = $state({ top: 0, height: 0, x: 0, ok: 0, bad: 0 })
  function measureFlow() {
    const ticks = cardsEl ? [...cardsEl.querySelectorAll<HTMLElement>('.tick')] : []
    if (!cardsEl || ticks.length < 2) return void (flow = { top: 0, height: 0, x: 0, ok: 0, bad: 0 })
    // After a send the line carries on only as far as the run did: to the step that failed, or the last that ran.
    // Steps after that never ran, so there is nothing to join them to. Before any send it shows the whole way.
    const states = ticks.map((t) => t.getAttribute('aria-label') ?? '')
    const { ok, bad } = flowFill(states)
    const box = cardsEl.getBoundingClientRect()
    const centre = (t: HTMLElement) => t.getBoundingClientRect().top + t.offsetHeight / 2 - box.top
    const first = ticks[0].getBoundingClientRect()
    const top = centre(ticks[0])
    const to = (i: number) => (i < 0 ? 0 : centre(ticks[i]) - top)
    // The grey track runs the whole way; the green fill runs to the last step that passed, and red carries on to the one that failed.
    flow = { top, height: centre(ticks[ticks.length - 1]) - top, x: first.left + first.width / 2 - box.left, ok: to(ok), bad: bad >= 0 ? to(bad) - to(ok) : 0 }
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
  // A step is one line, opened for what it is and how it went. A failed one starts open: its reason is what is looked for.
  let openSteps = $state<Record<string, boolean>>({})
  let overStep = $state('') // the step under a resting pointer

  // Cards the owner has folded, by heading; every card starts open.
  let foldedCards = $state(new Set<string>())
  function toggleCard(key: string) {
    const next = new Set(foldedCards)
    if (!next.delete(key)) next.add(key)
    foldedCards = next
  }
  let query = $state(kept.respQuery)
  let picked = $state(kept.respPicked)
  // The pane's own width: what the response chrome gives way to (a narrow pane drops its secondary words). The results of the rules
  // are in the footer (Results), and a chip in the header opens them; the body keeps all the height of the pane.
  let paneW = $state(0)
  const compact = $derived(paneW > 0 && paneW < 600)
  const chip = $derived(resultsChip(resultTry(view.node)))
  const headline = $derived(r ? headlineOf(r.code, r.passed, r.reason) : null)
  // The strip over the body says the status once; the tab shows it only when the strip is not on screen.
  // On every tab, so the status, time, size and how it came do not change place or style when the tab does.
  // Before: only on Response; the other tabs showed the code as a small pill in the tab and the facts as a boxed pill below.
  const showStrip = $derived(!!headline && !noReply)
  const extracted = $derived(extractedFigure(r?.extracted ?? []))
  // Simple stays quiet when all is well; anything that went wrong (a check, an extraction, a hook, a bad status) is one chip.
  const problems = $derived((tally && !tally.ok ? 1 : 0) + (extracted?.lost ? 1 : 0) + (hookFailed > 0 ? 1 : 0) + (headline?.tone === 'bad' ? 1 : 0))
  function openProblems() {
    if (hookFailed > 0) pickedTab = 'pipeline'
    else {
      showResultsSection(view.node, 'extract')
      openFooterTab('results')
    }
  }
  $effect(() => setNodeUi(view.node, { respTab: tab, respSection: section, respFormat: chosenFormat, respQuery: query, respPicked: picked }))
  // Expand all and Collapse all remount the tree with every node open or shut; `epoch` is the key that does it.
  // The folds are kept with the rest (lib/app/nodeui) for the response they were made on, and come back with it.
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
    if (!tree) {
      hitAt = stepMatch(hitAt, found.length, back) // the text views mark their matches and scroll to the one at
      return
    }
    hitAt = stepMatch(hitAt, hits.length, back)
    if (hitAt < 0) return
    picked = hits[hitAt]
    const row = [...(bodyEl?.querySelectorAll<HTMLElement>('[data-path]') ?? [])].find((el) => el.dataset.path === picked)
    row?.scrollIntoView({ block: 'nearest' })
  }
  // Before: typing a search over the pretty text showed the tree until the box was emptied; now the view stays.
  const shape = $derived(wanted)
  const tree = $derived(shape === 'tree' && jsonBody)
  const prettyShown = $derived(shape === 'json' && jsonBody && !!prettyText)
  const hits = $derived(tree && appliedQuery ? matchPaths(r?.bodyJson, appliedQuery) : [])
  // The text views (Pretty, Text, Raw) search the text itself: its matches are marked in it.
  const textShown = $derived((shape === 'text' || shape === 'raw') && !!codePart && !tree && !prettyShown)
  const found = $derived(prettyShown || textShown ? findText(codePart?.code ?? '', appliedQuery) : [])
  const hitCount = $derived(tree ? hits.length : found.length)
  // The rows a search keeps, worked out once for the tree instead of by every row.
  const visible = $derived(tree && appliedQuery ? visiblePaths(r?.bodyJson, appliedQuery, childPath) : null)
  // The picked value in full, with a JSON string laid out and a JWT read open.
  const pickedValue = $derived(tree && picked ? valueAt(r?.bodyJson, picked) : undefined)
  const valueView = $derived(pickedValue === undefined ? null : describeValue(pickedValue))
  // A value that does not fit its row: a long text, a text holding JSON, a token. An object or an array is not one, the
  // tree under it already shows what is in it, and its copy is in the actions' menu.
  // Before: picking any object or array opened the whole of it again under the tree, with a second copy button.
  const panelWanted = $derived(!!valueView && typeof pickedValue !== 'object' && (valueView.long || !!valueView.pretty || !!valueView.jwt))
  // An XML answer (WebDAV's 207 Multi-Status among them) is read in the window; a body that is not well-formed stays text.
  const xml = $derived(r?.bodyXml ? parseXml(r.bodyXml) : null)
  const xmlRoot = $derived(xml && 'root' in xml ? xml.root : null)
  const xmlPaths = $derived(xmlRoot ? pathsOf(xmlRoot) : new Map())
  const entries = $derived(xmlRoot ? multiStatus(xmlRoot) : null)
  const xmlTree = $derived(shape === 'tree' && !!xmlRoot)
  // The text of the XML element picked in the tree, for the result lane (an extraction takes it with the path as it is).
  const xmlPickedText = $derived(xmlTree && picked ? [...xmlPaths].find(([, p]) => p === picked)?.[0].text : undefined)
  // The views this body has, the likeliest first.
  const formats = $derived<TabItem[]>([
    ...(r?.table ? [{ id: 'rows', label: 'Rows' }] : []),
    ...(r?.bodyHtml ? [{ id: 'preview', label: 'Preview' }] : []),
    ...(mediaKinds.includes(r?.bodyKind ?? '') ? [{ id: 'media', label: r?.bodyKind === 'image' ? 'Image' : 'Binary' }] : []),
    { id: 'json', label: 'Pretty' },
    { id: 'tree', label: 'Tree' },
    ...(entries ? [{ id: 'status', label: 'Multi-status' }] : []),
    ...(app.advanced ? [{ id: 'text', label: 'Text' }] : []),
    { id: 'raw', label: 'Raw' },
  ])
  const statusList = $derived(shape === 'status' && !!entries)
  const rowsShown = $derived(shape === 'rows' && !!r?.table)
  const previewShown = $derived(shape === 'preview' && !!r?.bodyHtml)
  const mediaShown = $derived(shape === 'media' && mediaKinds.includes(r?.bodyKind ?? ''))
  const bodyShown = $derived(tree || prettyShown || xmlTree || statusList || rowsShown || previewShown || mediaShown)
  // The headers (and a gRPC call's trailers) are a tab beside the body, in every shape of the body.
  // Before: a line "2 headers" above the body unfolded into a table that pushed the body down.
  const headerTables = $derived((r?.received ?? []).filter((p) => p.kind === 'table' && (p.heading === 'Headers' || p.heading === 'Trailers')))
  const headerCount = $derived(r?.headerCount ?? 0)
  const headersShown = $derived(tab === 'received' && section === 'headers' && headerTables.length > 0)
  // The values the request extracted are a third part beside the body and the headers, in every kind of request.
  // Before: they were a table above the tabs, pushing the body down; for HTTP the headline opened them in the footer.
  const extractedTables = $derived((r?.received ?? []).filter((p) => p.kind === 'table' && p.heading === 'Extracted'))
  const extractedCount = $derived(extractedTables.reduce((n, p) => n + (p.rows?.length ?? 0), 0))
  // The strip names the extracted values too, unless the pane is narrow and the tab already says how many (a value that was lost still shows).
  const showExtracted = $derived(!!extracted && !(compact && extractedTables.length > 0 && !extracted.lost))
  // What the status chip says when hovered: the status in plain words.
  const chipTitle = $derived(r ? [r.title, statusMeaning(r.code)].filter(Boolean).join('. ') : '')
  // The short form of the Network tab: the route, the connection and its security, and the first certificate the server showed.
  const netSections = $derived((r?.network?.sections ?? []).filter((x) => ['route', 'connection', 'security'].includes(x.id)))
  const netCert = $derived(r?.network?.certs?.[0])
  const extractedShown = $derived(tab === 'received' && section === 'extracted' && extractedTables.length > 0)
  // What the Response tab lists. The tree shows the body itself, and the Timing tab the timings, so neither
  // is listed again here; the headers are in their own tab.
  const received = $derived(
    (r?.received ?? []).filter((p) => !headerTables.includes(p) && !extractedTables.includes(p) && !(bodyShown && p.kind === 'code') && !(r?.phases.length && p.heading === 'Timings')),
  )
  // The tree, the table and the multi-status list show only the body, so any other table (what a gRPC or message
  // request sent or got back) is kept above it. The extracted values have a tab of their own.
  const factParts = $derived(bodyShown ? received.filter((p) => p.kind === 'table') : [])
  const emptyHint: Record<string, string> = {
    received: 'Send the request to see its response.',
    sent: 'Send the request to see exactly what went out.',
    timing: 'Send the request to see where the time went.',
    network: 'Send the request to see how it travelled: the route, the connection and its security.',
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
  // The picked value is let go with a click outside the tree and its actions, with Escape, and when another response
  // arrives. What floats over the window (a menu, a dialog, their layers) is not outside: it works on the pick.
  // Before: a clicked value stayed selected for ever, and the only way to drop it was to pick another.
  // Inside the body box only a row and the actions under the picked value keep it: the empty space below the tree is outside.
  // Before: the whole box counted as inside, so a click on the blank part of it left the actions open.
  const KEEPS_PICK = '.layer, .portal, .scrim, [role="menu"], [role="dialog"], [role="alertdialog"], .valuepanel'
  function letGoOfPick(e: PointerEvent) {
    const t = e.target as Element | null
    if (!picked || !t?.isConnected || t.closest(KEEPS_PICK) || t.closest('.viewbar') || (bodyEl?.contains(t) && t.closest('.row, .actions'))) return
    picked = ''
  }
  function pickKey(e: KeyboardEvent) {
    if (e.key !== 'Escape' || !picked || e.defaultPrevented || document.querySelector('[role="menu"], [role="dialog"], [role="alertdialog"]')) return
    const at = document.activeElement
    if (at && at !== document.body && !paneEl?.contains(at)) return
    picked = ''
  }
  // The actions under the picked value stay in sight.
  $effect(() => {
    if (!picked) return
    void tick().then(() => bodyEl?.querySelector('[aria-label^="What to do with"]')?.scrollIntoView({ block: 'nearest' }))
  })
  // The first pick puts the hint away for good.
  $effect(() => {
    if (picked) markValueHintSeen()
  })
  let pickedFor = ''
  $effect(() => {
    const key = `${view.node}|${shownId}|${r?.at}`
    if (pickedFor && pickedFor !== key) untrack(() => (picked = ''))
    pickedFor = key
  })
  function windowKey(e: KeyboardEvent) {
    findKey(e)
    pickKey(e)
  }
  function findKey(e: KeyboardEvent) {
    if (!isFindKey(e) || !paneEl?.contains(document.activeElement)) return
    const box = paneEl.querySelector<HTMLInputElement>('input[type="search"]')
    if (!box) return
    e.preventDefault()
    box.focus()
    box.select()
  }
  function extract() {
    // The path is kept here: a click in the dialog is outside the tree and clears the pick before the name is given.
    const path = picked
    ui.prompt({
      title: 'Extract as variable',
      label: `Variable name for ${path}`,
      initial: '',
      done: async (name) => {
        try {
          await RequestService.ExtractAsVariable(view.node, name, path)
          ui.toast(`${name} is extracted from ${path}; the request is saved. Send it, and other requests can read {{${name}}}.`)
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
    void [nodeId, r?.at]
    compared = null
  })
  async function comparePrevious(id = 0) {
    try {
      compared = (await (id ? RequestService.CompareWith(view.node, id) : RequestService.ComparePrevious(view.node)))
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  async function copyReport() {
    try {
      const report = await RequestService.BugReport(view.node)
      await copy(report.text, 'for a bug report', bugReportNote(report.masked), false, { label: 'Show what was copied', run: () => (ui.copied = report.text) })
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  const TYPE_LANGUAGES: [string, string][] = [['typescript', 'TypeScript'], ['go', 'Go'], ['kotlin', 'Kotlin']]
  async function copyType(lang: string, label: string) {
    try {
      await copy((await RequestService.ResponseType(view.node, lang)) as string, `the ${label} type`)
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
  // What the "Why it failed" card did to the request before sending it again, for the line that follows a success. It
  // shows only while the latest send is the one right after the send that was fixed: the next send after that clears it.
  let applied = $state<{ label: string; fromId: number } | null>(null)
  let card = $state<DiagnosisCard>()
  /** The one-click fix of a rejected field, from the mark on its line of the body. */
  export function fixField(index: number) {
    return card?.fixField(index)
  }
  const afterFix = $derived(applied && r?.passed && !view.showingHistory && exchanges[1]?.id === applied.fromId ? applied.label : '')
  const exchangeOptions = $derived(exchanges.map((e) => ({ value: String(e.id), label: e.label })))
  function showExchange(i: number) {
    const e = exchanges[i]
    if (!e) return
    if (i === 0) void RequestService.ShowLatest(view.node)
    else void RequestService.ShowExchange(view.node, e.id)
  }

  // Send, then see what changed: the tree marks what differs from the last good response of this request. It is the
  // comparison "Compare with previous" makes (CompareWith), asked for on every arrival instead of from a menu. The
  // baseline is the nearest earlier send below 400 (lib/response/baseline): an error never becomes it.
  // The person can pick another send to compare with (Compare with…): it stays the baseline as new responses arrive, for
  // as long as it is older than what is shown, and it may be a send of another version of the request.
  let pickedBaseline = $state(kept.respBaseline)
  $effect(() => setNodeUi(view.node, { respBaseline: pickedBaseline }))
  const baseline = $derived(view.kind === 'http' && (tree || prettyShown) && isBaselineCode(r?.code) ? pickBaseline(exchanges, pickedBaseline || null) : null)
  // Go sends a whole new view on every event: what the effects below wait for are these plain values, so they do not
  // start again (and ask Go again) for an event that changed nothing they use.
  const baselineId = $derived(baseline?.id)
  const baselineAt = $derived(baseline ? baselineName(baseline, exchanges[Math.max(exchangeAt, 0)]?.version) : undefined)
  // The shown send and the newest send, by id: a response's time is only to the second, and two sends can share one.
  const shownId = $derived(exchanges[Math.max(exchangeAt, 0)]?.id)
  const newestId = $derived(exchanges[0]?.id)
  const sendingNow = $derived(view.sending)
  const newestAnswered = $derived(!!exchanges[0] && isAnswered(exchanges[0].label))
  // What an error response says instead of marks: which send the next good response will be compared with.
  const lastGood = $derived(view.kind === 'http' && (tree || prettyShown) && r && !isBaselineCode(r.code) ? pickBaseline(exchanges) : null)
  let diffed = $state<{ shown: number; baseline: number; diff: ResponseDiff } | null>(null)
  // As text, so a new view of the same request does not ask again: only a changed list of ignored fields does.
  const ignored = $derived(ignoredFor(view.node))
  const ignoredKey = $derived(JSON.stringify(ignored))
  $effect(() => {
    const node = nodeId
    const shown = shownId
    const id = baselineId
    const ignore = JSON.parse(ignoredKey) as string[]
    if (!shown || !id) return
    let current = true
    // A send that cannot be compared (it is gone from the history): then there are simply no marks. Go leaves the
    // ignored fields out, so a field ignored (or taken back) asks again.
    RequestService.CompareIgnoring(node, id, ignore).then(
      (d) => current && (diffed = { shown, baseline: id, diff: d }),
      () => current && (diffed = null),
    )
    return () => {
      current = false
    }
  })
  const marks = $derived(baselineId && baselineAt && diffed?.shown === shownId && diffed.baseline === baselineId ? buildMarks(diffed.diff, baselineAt) : null)
  let onlyChanges = $state(kept.respOnlyChanges)
  $effect(() => setNodeUi(view.node, { respOnlyChanges: onlyChanges }))
  // The view is the person's choice (lib/diffview, off at first): the comparison is always made, so the chip can say how
  // many values changed, but the tree is only drawn against it, and cut to the changes, when the view is on.
  const diffOn = $derived(diffView.on)
  const treeMarks = $derived(diffOn ? marks : null)
  // The headers are marked with the body, in their own table.
  const headerChanges = $derived(diffOn && tree && marks ? (diffed?.diff.headers ?? []) : [])
  const sectionTabs = $derived<TabItem[]>([
    { id: 'body', label: 'Body' },
    ...(headerTables.length ? [{ id: 'headers', label: 'Headers', ...(headerChanges.length ? { mark: true } : { count: headerCount }) }] : []),
    ...(extractedTables.length ? [{ id: 'extracted', label: 'Extracted', count: extractedCount }] : []),
  ])
  // What changed is marked in the tree: asking for it from another view goes there.
  function showChanges() {
    if (tree && diffOn) return setDiffView(false)
    if (!tree) chosenFormat = 'tree'
    setDiffView(true)
    // Only the headers differ: their tab is where the marks are.
    if (marks && !marks.total && marks.headers) section = 'headers'
  }
  // With no change left to show the whole body shows: an empty tree would look like a broken one.
  const onlyShown = $derived(diffOn && onlyChanges && !!marks && marks.total > 0)
  // The rows the tree keeps: what the search keeps and, with only changes, what changed.
  const treeVisible = $derived.by(() => {
    const changes = onlyShown && marks ? changedPaths(marks) : null
    if (!changes) return visible
    return visible ? new Set([...visible].filter((p) => changes.has(p))) : changes
  })
  function ignoreNow(path: string) {
    const pattern = ignoreField(view.node, path)
    if (pattern) ui.toast(`Ignoring ${pattern} in this request's comparisons. Undo it from "ignored" in the header.`)
  }
  // The baseline menu: the nearest good response, or any older answered send, those of another version of the request too.
  let baselineMenuAt = $state<MenuAt | null>(null)
  const baselineItems = $derived.by<MenuItem[]>(() => {
    const shownVersion = exchanges[Math.max(exchangeAt, 0)]?.version
    const auto = !baseline?.picked
    return [
      { label: 'The last good response', title: 'The nearest earlier response below 400: an error never becomes what responses are compared with', checked: auto, onselect: () => (pickedBaseline = 0) },
      ...baselineChoices(exchanges)
        .slice(0, 12)
        .map((e, i) => ({
          label: `${e.label}${e.version && shownVersion && e.version !== shownVersion ? ` · v${e.version}` : ''}`,
          title: 'Compare every response with this one until you choose another',
          checked: baseline?.picked === true && baseline.id === e.id,
          separated: i === 0,
          onselect: () => (pickedBaseline = e.id),
        })),
    ]
  })
  // What reads each value of the response (an extraction, a check, an outcome's rule), marked in the tree.
  const readMap = $derived(tree ? readsByPath(resultTry(view.node)?.reads ?? []) : null)
  const readCounts = $derived(readMap ? readsInside(readMap) : null)
  let ignoredAt = $state<MenuAt | null>(null)
  const ignoredItems = $derived<MenuItem[]>([
    ...ignored.map((p) => ({ label: `Stop ignoring ${p}`, onselect: () => stopIgnoring(view.node, p) })),
    { label: 'Stop ignoring all', separated: true, onselect: () => stopIgnoringAll(view.node) },
  ])
  // A send that finishes while this pane is open: the status pops once and the marks wash in. A response that was
  // already there (a tab switch, the picker) arrives quietly; so does a send that was cancelled or failed.
  let settling = $state(false)
  let sentId: number | undefined
  let wasSending = false
  $effect(() => {
    const sending = sendingNow
    if (sending && !wasSending) sentId = untrack(() => newestId)
    const arrived = wasSending && !sending && untrack(() => newestId) !== sentId && untrack(() => newestAnswered)
    wasSending = sending
    if (!arrived) return
    settling = true
    const t = setTimeout(() => (settling = false), tokenMs('--t-wash') + 100) // the wash of the marks runs the wash duration
    return () => {
      clearTimeout(t)
      settling = false
    }
  })

  // The actions on the response, in one menu: the header keeps what is read at a glance.
  let actionsAt = $state<MenuAt | null>(null)
  const actionItems = $derived.by<MenuItem[]>(() => {
    if (!r) return []
    const items: MenuItem[] = [
      ...(tab === 'received' ? [{ label: 'Copy body', onselect: copyBody }] : []),
      ...(tab === 'received' && !readonly && r.bodyJson !== undefined && r.bodyJson !== null ? TYPE_LANGUAGES.map(([lang, label]) => ({ label: `Copy as ${label} type`, title: 'A type declaration for this response’s body, to paste into your code', onselect: () => copyType(lang, label) })) : []),
      ...(tab === 'received' && tree && !headersShown && !extractedShown ? [{ label: 'Expand all', onselect: () => foldAll(true) }, { label: 'Collapse all', onselect: () => foldAll(false) }] : []),
      ...(readonly ? [] : requestItems()),
    ]
    if (r.table) items.push({ label: 'Copy as CSV', onselect: copyCsv })
    return items
  })
  // What acts on the request the response came from: not offered for a call of a run.
  const requestItems = (): MenuItem[] => {
    if (!r) return []
    return [
      { label: 'Pin as example…', separated: tab === 'received', onselect: pin },
      { label: 'Save body…', onselect: saveBody },
      { label: 'Compare with previous', title: 'How this response differs from the one sent before it: status, headers and body', onselect: () => comparePrevious() },
      // Any other of the picker's sends, not only the one before: the label is the one the picker shows.
      ...exchanges.filter((e) => !e.current).slice(0, MAX_COMPARE).map((e) => ({ label: `Compare with ${e.label}`, title: 'How this response differs from that one', onselect: () => comparePrevious(e.id) })),
      { label: 'Copy for a bug report', title: 'The request and this response as Markdown, with credentials masked', onselect: copyReport },
    ]
  }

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

<!-- The actions on the picked value, on the line under it in the tree. -->
{#snippet pickActions()}
  {#if !readonly}<PickBar {view} {picked} pickedValue={tree ? pickedValue : xmlTree ? xmlPickedText : undefined} onextract={extract} onignore={tree && diffOn ? ignoreNow : undefined} onadded={(section) => { showResultsSection(view.node, section); openFooterTab('results') }} />{/if}
{/snippet}

{#snippet timeline(rows: typeof view.pipeline)}
  <div class="cards" bind:this={cardsEl} style:--flow-top={`${flow.top}px`} style:--flow-h={`${flow.height}px`} style:--flow-x={`${flow.x}px`} style:--flow-ok={`${flow.ok}px`} style:--flow-bad={`${flow.bad}px`}>
    {#if flow.height > 0}<span class="flow" aria-hidden="true"><span class="fill"></span><span class="fill bad"></span></span>{/if}
    <!-- By position: two hook steps may have the same name (a collection's and a request's). Before: keyed by the name,
         the second one threw and the pane stopped drawing. -->
    {#each groupPipeline(rows) as g, gi (gi)}
      {@const key = g.title || g.steps[0].title}
      {@const folded = g.title !== '' && foldedCards.has(key)}
      <div class="hcard {g.tone}">
        {#if g.title}
          <button class="chead" aria-expanded={!folded} onclick={() => toggleCard(key)}>
            <span class="chev" class:shut={folded}><Icon name="chevd" size="sm" /></span>
            <h5>{g.title}</h5>
            <span class="count">{g.steps.length} {g.steps.length === 1 ? 'step' : 'steps'}</span>
          </button>
        {/if}
        {#if !folded}
          <ol class="timeline" in:slideRow out:slideRow>
            {#each g.steps as row, i}
              {@const id = `${gi}/${i}/${row.title}`}
              {@const about = row.kind === 'api' ? `${row.method ?? ''} ${row.tip ?? ''}`.trim() : row.detail}
              {@const pinned = openSteps[id] ?? row.state === 'failed'}
              {@const opened = pinned || overStep === id}
              <li class="tl {row.state}" class:api={row.kind === 'api'} class:builtin={row.kind === 'builtin'} data-open={opened ? '' : undefined} use:changed={row.state} use:dwell={() => (overStep = id)} onpointerleave={() => (overStep = '')}>
                <span class="tick pingmark" aria-label={row.state}>{#if row.state === 'passed'}<Icon name="tick" size="sm" stroke={2.4} />{:else if row.state === 'failed'}<Icon name="cross" size="sm" stroke={2.4} />{:else if row.state === 'running'}…{:else if row.state === 'not-run'}<Icon name="pause" size="xs" />{:else if row.state === 'saved'}<Icon name="clock" size="xs" />{:else}<i class="idle" aria-hidden="true"></i>{/if}</span>
                <div class="what">
                  <button type="button" class="stline" aria-expanded={opened} onclick={() => { openSteps[id] = !pinned; if (pinned) overStep = '' }}>
                    <span class="st">{row.title}</span>{#if row.kind === 'builtin'}<span class="tag">built in</span>{/if}{#if row.state === 'not-run'}<span class="tag paused">{row.kind === 'builtin' ? 'paused' : 'not run'}</span>{/if}
                  </button>
                  {#if opened}
                    <div class="stmore" in:slideRow out:slideRow>
                      <span class="muted-note">{about}</span>
                      {#if row.reason}<div class="err" class:off={row.state === 'not-run'}>{row.reason}</div>{/if}
                    </div>
                  {/if}
                </div>
                {#if row.kind === 'builtin'}
                  <!-- The version's own schemas.infer: saved with the request, like its other settings. The icon is what a
                       press does: pause while it runs, play while it is paused. -->
                  {@const paused = row.state === 'not-run'}
                  <button class="switch" class:paused title={paused ? 'Turn on for this request' : 'Turn off for this request'} aria-label={paused ? 'Turn on for this request' : 'Turn off for this request'} onclick={() => RequestService.SetSchemasInfer(view.node, paused)}>
                    <Icon name={paused ? 'play' : 'pause'} size="sm" />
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

<svelte:window onkeydown={windowKey} />
<!-- Not a closer of anything (Menu and Popover own those): a press outside the tree lets go of the picked value. -->
<svelte:document onpointerdown={letGoOfPick} />

<!-- Every action on the response is in this one menu (a button, so the keyboard reaches it; the arrow keys move in it). It sits at the end of the
     result line, or, with no strip, in the row above the body. Before: it always had a row of its own, which took the height of a line from the body. -->
{#snippet actionsMenu()}
  <span class="acts"><IconButton icon="more" size="md" label="Actions on this response" hint="Actions on this response: copy, save, pin, compare" aria-haspopup="menu" aria-expanded={!!actionsAt} onclick={(e) => (actionsAt = actionsAt ? null : anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { end: true }))} /></span>
  {#if actionsAt}<Menu at={actionsAt} minWidth={190} label="Actions on this response" items={actionItems} onclose={() => (actionsAt = null)} />{/if}
{/snippet}

<section aria-busy={view.sending} tabindex="-1" bind:this={paneEl} bind:clientWidth={paneW}>
  <div class="sr" role="status" aria-live="polite">{announced}</div>
  <div class="bar">
    <Tabs label="Response" bare items={toned} active={tab} onpick={(id) => (pickedTab = id as RespTab)}>
      {#snippet after(t)}
        <!-- Every tab is there before a send, as httpie has it: each says "Not sent" until there is something to show. -->
        {#if t.id === 'received'}
          {#if r && showStrip && headline}<span class="popwrap" class:pop={settling} title={chipTitle}><Status tone={headline.tone}><span class="num">{r.code}</span>{#if headline.words}<span class="words">{headline.words}</span>{/if}</Status></span>
          {:else if r}{@const pill = statusPill(r.code, r.passed)}<span class="popwrap" class:pop={settling}><Status tone={pill.tone}>{pill.text}</Status></span>{:else if view.sending}<b class="tone">…</b>{/if}
        {:else if t.id === 'pipeline' && pipeTone}<b class="tone {pipeTone}">●</b>{/if}
      {/snippet}
    </Tabs>
    <!-- Outside the tabs, which scroll sideways when they do not fit: the menu must not go with them. -->
    {#if tab === 'received' && r && !noReply}<span class="barend">{@render actionsMenu()}</span>{/if}
  </div>
  {#if testFailed && tab === 'received'}<ConnectionFailed node={view.node} info={testFailed} />{/if}
  {#if tab === 'pipeline'}
    <div class="body col">
      {#if hookSteps.length}
        <p class="sum">
          {hookSteps.length} {hookSteps.length === 1 ? 'hook' : 'hooks'}
          {#if hookPassed}<span class="okc"><Mark g="✓ {hookPassed}" /></span>{/if}
          {#if hookFailed}<span class="badc"><Mark g="✗ {hookFailed}" /></span>{/if}
          {#if hookWaiting}<span class="muted-note">○ {hookWaiting} not run</span>{/if}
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
    <!-- The stage Go reports while the request is in flight: where a slow send is spending its time. -->
    <p class="muted-note" role="status">{isPhase(view.sendPhase) ? `Sending: ${phaseWords[view.sendPhase]}…` : 'Sending…'}</p>
    <!-- The body's place is held, so the pane does not go blank and then jump when the answer arrives. -->
    {#if view.live.length}<MessageFeed messages={view.live} live />{:else}<Skeleton rows={5} label="Waiting for the response" />{/if}
  {:else if !r && view.sendError}
    <p class="err sel"><strong>{SEND_FAILED}</strong> <Problem text={view.sendError} /></p>
  {:else if !r}
    <EmptyState icon="notsent" title="Not sent" hint={emptyHint[tab] ?? emptyHint.received} />
  {:else}
    <!-- A send that did not produce a response says so above the one from before, which is dimmed and dated.
         Before: the old response and its green pill stayed as they were, and the reason was a small muted line
         that was not shown at all when the old response had notes of its own. -->
    {#if banner}
      <div class="refused" class:quiet={!banner.error} role={banner.error ? 'alert' : undefined}>
        {#if banner.error}<p class="err sel"><strong>{banner.heading}</strong> <Problem text={banner.error} /></p>{/if}
        {#if banner.note}<p class="muted-note">{banner.note}</p>{/if}
      </div>
    {/if}
    <!-- Why a failed send failed: only for a response Flowi can explain (Go leaves the diagnosis out when the send was
         refused and the response is an older one), and outside the dimmed wrapper, which is for that older response. -->
    {#if tab === 'received' && r.diagnosis && !readonly}
      {#key r.at}
        <DiagnosisCard bind:this={card} {view} diagnosis={r.diagnosis} {onresend} {onfield} {onshowfield} onticket={view.showingHistory ? undefined : copyReport} onapplied={(label) => (applied = { label, fromId: exchanges[Math.max(exchangeAt, 0)]?.id ?? -1 })} />
      {/key}
    {:else if afterFix && tab === 'received'}
      <p class="went" role="status"><Mark g="✓ It went through after: {afterFix}." /></p>
    {/if}
    <div class="prev" class:stale={previous}>
    <!-- One strip: the status code with its Status mark (a shape as well as a colour), the time and the protocol, a button for
         the rest of how the response came (the compression, the sizes, the redirects), and what the checks and the
         extractions did, as ghost buttons that open the panel at the foot. Under it, where the time went. Before: a pill of
         codes and sizes that did not say what they were, and a time that could only be taken apart in the Timing tab. -->
    {#if showStrip && headline}
      <div class="strip" role="group" aria-label="Result of the send" title={r.title}>
        <!-- What the request's checks, extractions and outcome rule do with this response is in the footer: these open it. -->
        {#snippet resultsFigures()}
          {#if app.advanced && !readonly}
            <span class="results">
              {#if view.kind === 'http'}
                {@const figure = checksFigure(chip)}
                <!-- A check written in a hook is a check: Before, a send it failed said "Checks none" beside "assertion failed". -->
                {#if figure === 'None' && hookFailed > 0}
                  <Button small variant="ghost" title="A check in this request's hooks did not pass: open Hooks to see which" onclick={() => (pickedTab = 'pipeline')}><span class="cdot bad" aria-hidden="true"></span><span class="k">Checks</span> <b class="num bad">{hookFailed} failed in Hooks</b></Button>
                {:else}
                <Button small variant="ghost" pressed={footerDock.open === 'results'} aria-label="Results: {chip.text}" title={figure === 'None' ? 'This request has no checks yet: open the panel at the foot of the window to add some' : 'What the checks, extractions and outcome rules do with this response, tried without sending: open them in the panel at the foot of the window'} onclick={() => toggleFooterTab('results')}><span class="cdot {chip.tone}" class:none={figure === 'None'} aria-hidden="true"></span><span class="k">Checks</span> <b class="num {chip.tone}" class:none={figure === 'None'}>{figure === 'None' ? 'none' : figure}</b></Button>
                {/if}
              {/if}
              {#if tally && view.kind !== 'http'}
                {#if onchecks}<Button small variant="ghost" title="How many of this request's checks passed: open them" onclick={onchecks}><span class="k">Checks</span> <b class="num" class:ok={tally.ok} class:bad={!tally.ok}><Mark g={`${tally.ok ? '✓' : '✗'} ${tally.text}`} /></b></Button>
                {:else}<span class="figure"><span class="k">Checks</span> <b class="num" class:ok={tally.ok} class:bad={!tally.ok}><Mark g={`${tally.ok ? '✓' : '✗'} ${tally.text}`} /></b></span>{/if}
              {/if}
              {#if extracted && showExtracted && view.kind === 'http'}
                <Button small variant="ghost" title={extractedTables.length ? `${extracted.title}. Show the values` : `${extracted.title}. Open the values in the panel at the foot of the window`} onclick={() => { if (extractedTables.length) { pickedTab = 'received'; section = 'extracted' } else { showResultsSection(view.node, 'extract'); openFooterTab('results') } }}><span class="k">Extracted</span> <b class:bad={extracted.lost}>{extracted.text}</b></Button>
              {:else if extracted && showExtracted}<span class="figure" title={extracted.title}><span class="k">Extracted</span> <b class:bad={extracted.lost}>{extracted.text}</b></span>{/if}
            </span>
          {/if}
        {/snippet}
        <div class="line">
          <!-- Each figure that has more behind it opens it: the time, where it went; the protocol, how the request travelled; the size, how the response came. -->
          {#if r.took && app.advanced && timing.length}
            <Button small variant="ghost" aria-haspopup="dialog" aria-expanded={!!timingAt} aria-label="Where the time went: {r.took}" title="Where the time went: the bar under the address, with its figures" onclick={(e) => (timingAt = timingAt ? null : anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect()))}><span class="fig num {tookTone(r.took)}"><CountUp text={r.took} on={settling} /></span> <Icon name="chevd" size="xs" /></Button>
          {:else if r.took}<span class="fig num {tookTone(r.took)}" title="Time the send took"><CountUp text={r.took} on={settling} /></span>{/if}
          {#if app.advanced && r.detail.proto && netSections.length}
            <Button small variant="ghost" aria-haspopup="dialog" aria-expanded={!!netAt} aria-label="How the request travelled: {r.detail.proto}" title="How the request travelled: route, protocol, security and certificate" onclick={(e) => (netAt = netAt ? null : anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect()))}><span class="fig">{r.detail.proto}</span> <Icon name="chevd" size="xs" /></Button>
          {:else if app.advanced && r.detail.proto}<span class="fig" title="The version of HTTP the server answered with">{r.detail.proto}</span>{/if}
          {#if app.advanced && r.detail.rows.length}
            <Button small variant="ghost" aria-haspopup="dialog" aria-expanded={!!detailAt} aria-label="How the response came: {r.detail.encoding ? r.detail.encoding + ', ' : ''}{r.size}" title="How the response came: the compression, the sizes and the redirects" onclick={(e) => (detailAt = detailAt ? null : anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect()))}>{r.detail.encoding || r.size} <Icon name="chevd" size="xs" /></Button>
          {:else if r.size}<span class="fig num" title="Size of the response body">{r.size}</span>{/if}
          {#if r.origin}<span class="fig kept" title="This response was not sent just now">{r.origin}</span>{/if}
          <span class="grow"></span>
          {@render resultsFigures()}
          {#if problems && !readonly}<Button small variant="ghost" danger aria-label="{problems} {problems === 1 ? 'problem' : 'problems'}: show why" title="Show what went wrong" onclick={openProblems}><Icon name="alert" size="xs" /> {problems} {problems === 1 ? 'problem' : 'problems'} <Icon name="chevd" size="xs" /></Button>{/if}
        </div>
      </div>
      {#if netAt}
        <Popover x={netAt.x} y={netAt.y} width={340} height={80 + netSections.reduce((n, x) => n + 30 + x.facts.length * 22, 0) + (netCert ? 110 : 0)} maxHeight="70vh" label="How the request travelled" onclose={() => (netAt = null)}>
          {#each netSections as sec (sec.id)}
            <h4 class="nethead">{sec.title}</h4>
            <dl class="how">{#each sec.facts as f, i (i)}<dt>{f.label}</dt><dd class:mono={f.mono}>{f.value}</dd>{/each}</dl>
          {/each}
          {#if netCert}
            <h4 class="nethead">Certificate</h4>
            <dl class="how"><dt>Issued to</dt><dd>{netCert.subject}</dd><dt>Issued by</dt><dd>{netCert.issuer}</dd><dt>Valid</dt><dd>{netCert.valid}</dd></dl>
          {/if}
          <Button small variant="ghost" onclick={() => { netAt = null; pickedTab = 'network' }}>Open the Network tab</Button>
        </Popover>
      {/if}
      {#if timingAt}
        <Popover x={timingAt.x} y={timingAt.y} width={280} height={60 + timing.length * 26 + 56} label="Where the time went" onclose={() => (timingAt = null)}>
          <ul class="phases">
            {#each timing as t (t.name)}<li><span class="pdot {t.kind}" aria-hidden="true"></span><span class="qname">{phaseWord(t.name)}</span><span class="qms num">{phaseTime(t.ms)}</span></li>{/each}
            <li class="ptotal"><span class="qname">Total</span><span class="qms num">{r.took}</span></li>
          </ul>
          <Button small variant="ghost" onclick={() => { timingAt = null; pickedTab = 'timing' }}>Open the Timing tab</Button>
        </Popover>
      {/if}
      {#if detailAt}
        <Popover x={detailAt.x} y={detailAt.y} width={320} height={230} label="How the response came" onclose={() => (detailAt = null)}>
          <dl class="how">{#each r.detail.rows as row (row.label)}<dt title={row.hint}>{row.label}</dt><dd>{row.value}</dd>{/each}</dl>
        </Popover>
      {/if}
    {/if}
    <!-- The rows above the body: they may take up to 40% of the pane together and scroll inside that, so the body keeps the rest. -->
    <div class="chrome">
    {#if !noReply}<ConformanceNotes findings={r.conformance} />{/if}
    {#if r.diags.length && !noReply}
      <details use:folding class="note" open={r.diags.length < 4}>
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
    <header class:picks={compact && exchanges.length > 1}>
      {#if exchanges.length > 1}
        <span class="picker" role="group" aria-label="Responses of this request">
          <Button small variant="ghost" aria-label="Older response" title="Older response" disabled={exchangeAt < 0 || exchangeAt >= exchanges.length - 1} onclick={() => showExchange(exchangeAt + 1)}>←</Button>
          <Dropdown title="Pick one of the last sends of this request" options={exchangeOptions} value={String(exchanges[Math.max(exchangeAt, 0)]?.id)} onpick={(id) => showExchange(exchanges.findIndex((e) => String(e.id) === id))} />
          <Button small variant="ghost" aria-label="Newer response" title="Newer response" disabled={exchangeAt <= 0} onclick={() => showExchange(exchangeAt - 1)}>→</Button>
        </span>
      {/if}
      {#if app.advanced && r.hops.length}
        <Button small variant="ghost" aria-expanded={showHops} title="The redirects this response passed through" onclick={() => (showHops = !showHops)}>{r.detail.redirects} <Icon name={showHops ? 'chevd' : 'chevr'} size="xs" /></Button>
      {/if}
      <!-- The picker's label already says the time; with one response the strip does. -->
      {#if app.advanced && !showStrip && exchanges.length < 2}<span class="muted-note">{r.at}</span>{/if}
      {#if app.advanced && !showStrip && r.origin}<span class="muted-note">{r.origin}</span>{/if}
      {#if app.advanced && tab === 'received' && marks}
        <span class="chg" class:same={isSame(marks)} role="status" title={[compact ? changeSummary(marks) + '.' : '', moreNote(marks), baseline?.picked ? 'Compared with the response you picked.' : 'Compared with the last good response of this request.'].filter(Boolean).join(' ')}>{#if isSame(marks)}<Mark g="✓ " />{/if}{compact ? shortSummary(marks) : changeSummary(marks)}</span>
        <Button small variant="ghost" pressed={diffOn && tree} title={diffOn && tree ? 'Showing what changed in the headers and body: click for the plain response' : 'Mark what changed in the headers and body against the last good response'} onclick={showChanges}>{compact ? 'Changes' : 'Show changes'}</Button>
        {#if diffOn && tree && marks.total}<span class="opt"><Checkbox checked={onlyChanges} onchange={(on) => (onlyChanges = on)} title="Show only the values that changed">Only changes</Checkbox></span>{/if}
      {:else if app.advanced && tab === 'received' && lastGood && diffOn}
        <span class="chg note" title="An error never becomes what responses are compared with: the next good response is compared with the one from {lastGood.at}.">Last good: {lastGood.at}</span>
      {/if}
      {#if app.advanced && tab === 'received' && tree && diffOn && baselineChoices(exchanges).length}
        <Button small variant="ghost" aria-haspopup="menu" aria-expanded={!!baselineMenuAt} title="Choose which earlier response this one is compared with" onclick={(e) => (baselineMenuAt = baselineMenuAt ? null : anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect()))}>Compare with… <Icon name="chevd" size="xs" /></Button>
        {#if baselineMenuAt}<Menu at={baselineMenuAt} minWidth={230} label="Compare this response with" items={baselineItems} onclose={() => (baselineMenuAt = null)} />{/if}
      {/if}
      {#if app.advanced && tab === 'received' && tree && diffOn && ignored.length}
        <Button small variant="ghost" aria-haspopup="menu" aria-expanded={!!ignoredAt} title="Fields left out of the marks for this request" onclick={(e) => (ignoredAt = ignoredAt ? null : anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect()))}>{ignored.length} ignored</Button>
        {#if ignoredAt}<Menu at={ignoredAt} minWidth={190} label="Fields left out of the marks" items={ignoredItems} onclose={() => (ignoredAt = null)} />{/if}
      {/if}
    </header>
    {#if tab === 'received' && !headersShown && !extractedShown && factParts.length}<div class="facts"><Parts parts={factParts} /></div>{/if}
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
        {#each diffNotes(compared) as note}<p class="muted-note">{note}</p>{/each}
      </section>
    {/if}
    {#if showHops && r.hops.length}<ol class="hops" aria-label="Redirects">{#each r.hops as h, i (i)}<li>{h}</li>{/each}</ol>{/if}
    </div>
    <!-- One row over the response: its two parts, then what belongs to the part in front. -->
    {#if tab === 'received' && !noReply}
      <div class="viewbar">
        {#if headerTables.length || extractedTables.length}
          <Tabs label="Response part" bare size="sm" items={sectionTabs} active={headersShown ? 'headers' : extractedShown ? 'extracted' : 'body'} onpick={(id) => (section = id === 'body' ? '' : id)}>
            {#snippet after(t)}
              {#if t.id === 'headers' && headerChanges.length}<span class="changed">{headerChanges.length} changed</span>{/if}
            {/snippet}
          </Tabs>
        {/if}
        {#if headersShown}
          <span class="grow"></span>
          {#if headerCount >= 8}<input class="narrow" type="search" placeholder="Filter headers" aria-label="Filter headers" bind:value={headerQuery} spellcheck="false" />{/if}
        {:else if extractedShown}
          <span class="grow"></span>
        {:else}
          {#if tree || prettyShown || xmlTree || textShown}
            <input type="search" placeholder={compact ? 'Search' : 'Search the body'} bind:value={query} spellcheck="false" onkeydown={(e) => e.key === 'Enter' && goHit(e.shiftKey)} />
            {#if query && !xmlTree}
              <span class="muted-note hitcount" role="status">{hitCount ? `${hitAt >= 0 ? hitAt + 1 + ' of ' : ''}${hitCount}${hitCount >= MATCH_LIMIT ? '+' : ''}` : 'No matches'}</span>
              <Button small variant="ghost" disabled={!hitCount} title="Previous match (Shift+Enter)" onclick={() => goHit(true)}>↑</Button>
              <Button small variant="ghost" disabled={!hitCount} title="Next match (Enter)" onclick={() => goHit(false)}>↓</Button>
            {/if}
          {:else}<span class="grow"></span>{/if}
          <span class="formats"><Segmented label="Body format" items={formats} value={shape} onpick={pickFormat} /></span>
        {/if}
      </div>
    {/if}
    {#if tab === 'received' && noReply}
      <!-- The banner above says why; without it (an older send picked from the list) the notes of the record do. -->
      {#if !banner && !r.diagnosis}
        <div class="refused">
          <p class="err sel"><strong>{SEND_FAILED}</strong> {#if r.diags.length}<Problem text={r.diags.join('\n')} />{:else}No response came back.{/if}</p>
        </div>
      {/if}
    {:else if tab === 'timing' && !r.phases.length}
      <EmptyState icon="clock" title="No timings" hint="This send did not record where its time went." />
    {:else if tab === 'network' && !r.network.kind}
      <EmptyState icon="globe" title="No network details" hint="This send did not record how it travelled." />
    {:else if tab === 'network'}
      <div class="body"><NetworkView net={r.network} /></div>
    {:else if tab === 'messages' && !r.messages.length}
      <EmptyState icon="stream" title="No messages" hint="Nothing was sent or received." />
    {:else if tab === 'timing'}
      {@const end = Math.max(...r.phases.map((p) => p.startMs + p.ms))}
      {@const total = Math.max(end, 1)}
      <div class="body">
        {#each r.phases as p}
          <div class="phase"><span class="pname">{p.name}</span>
            <div class="track"><div class="bar2 {kindOf(p.name)}" style:margin-left={`${(p.startMs / total) * 100}%`} style:width={`${Math.max((p.ms / total) * 100, 0.8)}%`}></div></div>
            <span class="pms">{p.ms.toFixed(1)} ms</span></div>
        {/each}
        <!-- The whole send: where the last phase ends, which also counts any gaps between phases. -->
        <div class="phase total"><span class="pname">Total</span><span></span><span class="pms">{end.toFixed(1)} ms</span></div>
      </div>
    {:else if tab === 'messages'}
      <div class="body"><MessageFeed messages={r.messages} /></div>
    {:else if headersShown}
      <div class="body sheet"><Parts parts={headerTables} changes={headerChanges} query={headerQuery} sheet /></div>
    {:else if extractedShown}
      <div class="body sheet"><Parts parts={extractedTables} sheet /></div>
    {:else if tab === 'received' && rowsShown && r.table}
      <div class="body">
        <ResultGrid table={r.table} />
      </div>
    {:else if tab === 'received' && previewShown}
      <!-- A page from a server: sandbox="" turns off scripts, forms, popups and same-origin access. -->
      <iframe class="preview" title="Preview of the response page" sandbox="" srcdoc={r.bodyHtml}></iframe>
    {:else if tab === 'received' && mediaShown}
      <div class="body"><BodyMedia {r} onsave={saveBody} /></div>
    {:else if tab === 'received' && (tree || prettyShown)}
      {#if prettyShown}
        <div class="body well pretty" class:arrive={settling}>
          <!-- Before: Pretty, the usual view, ignored a click and nothing said Tree takes it. -->
          {#if !valueHint.seen}<p class="legend hint">To check a value or take it into a variable, <Button small variant="link" onclick={() => (chosenFormat = 'tree')}>open Tree</Button> and click it.</p>{/if}
          <Code text={prettyText ?? ''} lang="json" {found} at={hitAt} />
        </div>
      {:else}
      <div class="body well mono" class:arrive={settling} role="tree" aria-label="Response body" tabindex="-1" bind:this={bodyEl} onkeydown={treeKey} onscroll={(e) => setNodeUi(view.node, { respScroll: e.currentTarget.scrollTop })}>
        {#key fold.epoch}
          <JsonNode value={r.bodyJson} name="$" path="$" selected={picked} query={appliedQuery} visible={treeVisible} onpick={(p) => (picked = p)} all={fold.all} deep={smallBody} {folds} {onfold} marks={treeMarks} only={onlyShown} fresh={settling} onignore={diffOn ? ignoreNow : undefined} reads={readMap} readsBelow={readCounts} actions={pickActions} />
        {/key}
        {#if !picked && !valueHint.seen}<p class="legend hint">Click a value to check it or take it into a variable.</p>{/if}
        {#if treeMarks && marks && marks.total}<p class="legend">Marks: <b class="m-chg">~</b> changed · <b class="m-add">+</b> new · <b class="m-del">−</b> gone. Hover a changed value to see what it was.</p>{/if}
      </div>
      {/if}
      {#if valueView && panelWanted}
        <section class="valuepanel" aria-label="The picked value">
          <header>
            <code class="path">{picked}</code>
          </header>
          {#if valueView.jwt}
            <p class="muted-note">A JSON Web Token, read open. Its signature is not checked here.</p>
            <pre class="vtext">{JSON.stringify(valueView.jwt.header, null, 2)}</pre>
            <pre class="vtext">{JSON.stringify(valueView.jwt.payload, null, 2)}</pre>
          {:else}
            <pre class="vtext">{valueView.pretty || valueView.text}</pre>
          {/if}
        </section>
      {/if}
    {:else if tab === 'received' && xmlTree && xmlRoot}
      <div class="body well mono" bind:this={bodyEl}>
        <XmlNode el={xmlRoot} paths={xmlPaths} selected={picked} {query} onpick={(p) => (picked = p)} actions={pickActions} />
      </div>
    {:else if tab === 'received' && statusList && entries}
      <div class="body">
        <p class="muted-note">{entries.length} {entries.length === 1 ? 'resource' : 'resources'} in the answer</p>
        {#each entries as e}
          <div class="ms">
            <div class="mshead"><code class="mshref">{e.href}</code>{#if e.status}<span class="mstat bad">{e.status}</span>{/if}</div>
            {#each e.props as p}
              <div class="msprop"><span class="mskey">{p.name}</span><span class="msval">{p.value || '—'}</span><span class="mstat" class:bad={!p.status.includes(' 2')}>{p.status}</span></div>
            {/each}
          </div>
        {/each}
      </div>
    {:else if tab === 'sent'}
      <SentView parts={r.sent} kind={view.kind} />
    {:else}
      <div class="body">
        <Parts parts={received} findIn={textShown ? codePart : undefined} {found} at={hitAt} />
      </div>
    {/if}
    </div>
  {/if}
</section>

<style>
  /* The status pops once when a send arrives (the reduced-motion rule in app.css makes it instant). */
  .popwrap { display: inline-flex; }
  /* The body of a send that has just answered is uncovered from the top, so it reads as arriving. */
  .body.arrive > :global(*) { animation: unroll var(--t-slow) var(--ease-out); }
  @keyframes unroll { from { clip-path: inset(0 0 100% 0); transform: translateY(-4px); } to { clip-path: inset(0 0 0 0); } }
  .popwrap.pop { animation: statuspop var(--t-slow) var(--ease-out); }
  /* The strip: the status (code and words, with its Status mark) first, the time and the size beside it, and the buttons that open the checks and the values at the right. */
  .strip { container-type: inline-size; flex: none; padding: var(--sp-1) var(--sp-1) 0 var(--sp-2); border-bottom: 1px solid var(--line); -webkit-user-select: text; user-select: text; }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-3); }
  /* A narrow strip: closer figures, the spacer takes no room, and below that the word "Checks" goes (its button still says what it is), so the
     checks and the actions stay on the line with the status instead of taking a row of their own. */
  @container (max-width: 520px) {
    .line { column-gap: var(--sp-1-5); }
    .line > .grow { margin-inline: calc(var(--sp-1-5) * -1); }
  }
  @container (max-width: 430px) { .results .k { display: none; } }
  .popwrap .words { font-weight: var(--fw-normal); margin-left: var(--sp-1); }
  .fig { color: var(--muted); font-size: var(--fs-sm); white-space: nowrap; }
  .fig.slow { color: var(--warn); }
  .fig.verySlow { color: var(--fail-text); }
  .fig.kept { font-style: italic; }
  /* The checks and extractions stay together: when the strip is narrow they wrap as a pair, not one word at a time. */
  .results { display: inline-flex; align-items: center; gap: var(--sp-1); white-space: nowrap; }
  .cdot { width: 7px; height: 7px; border-radius: var(--r-pill); background: var(--muted); margin-right: var(--sp-1); display: inline-block; }
  .cdot.ok { background: var(--ok); }
  .cdot.bad { background: var(--fail-text); }
  .cdot.none { background: transparent; box-shadow: inset 0 0 0 1.5px var(--muted); }
  .strip b.none { color: var(--muted); font-weight: var(--fw-normal); }
  /* The figures behind the coloured bar under the address: a dot in the segment's colour, the phase, its time. */
  .phases { list-style: none; margin: 0 0 var(--sp-2); padding: 0; display: grid; gap: var(--sp-1); font-size: var(--fs-sm); }
  .phases li { display: grid; grid-template-columns: auto 1fr auto; align-items: center; gap: var(--sp-2); }
  .phases .ptotal { border-top: 1px solid var(--line); padding-top: var(--sp-1); font-weight: var(--fw-strong); grid-template-columns: 1fr auto; }
  .qname { color: var(--muted); }
  .ptotal .qname { color: inherit; }
  .qms { font-variant-numeric: tabular-nums; }
  .pdot { width: 7px; height: 7px; border-radius: var(--r-pill); }
  .pdot.setup { background: var(--data); }
  .pdot.wait { background: var(--info); }
  .pdot.download { background: var(--ok); }
  /* The popover's rows: the label with the explanation on hover (dotted underline says so), and the value. */
  .nethead { margin: var(--sp-2) 0 var(--sp-1); color: var(--muted); font-size: var(--fs-sm); font-weight: var(--fw-strong); }
  dl.how dd.mono { font-family: var(--mono); }
  dl.how { display: grid; grid-template-columns: max-content 1fr; gap: var(--sp-1) var(--sp-4); margin: 0; font-size: var(--fs-sm); }
  dl.how dt { color: var(--muted); cursor: help; text-decoration: underline dotted; text-underline-offset: 3px; }
  dl.how dd { margin: 0; text-align: right; font-variant-numeric: tabular-nums; -webkit-user-select: text; user-select: text; }
  .strip .k { color: var(--muted); font-weight: var(--fw-normal); }
  .strip b { font-weight: var(--fw-strong); }
  .strip b.ok { color: var(--ok); }
  .strip b.bad { color: var(--fail-text); }
  .strip b.slow { color: var(--warn); }
  .strip b.verySlow { color: var(--fail-text); }
  .figure { font-size: var(--fs-sm); white-space: nowrap; }
  @keyframes statuspop { from { transform: scale(0.82); opacity: 0; } 60% { transform: scale(1.06); } }
  /* What changed since the last good response, in the header: the words carry the meaning, the tint only helps. */
  .chg { padding: 1px var(--sp-2-5); border-radius: var(--r-pill); background: var(--warn-t); color: var(--warn); font: var(--fw-strong) var(--fs-sm)/18px var(--font, system-ui); font-variant-numeric: tabular-nums; }
  .chg.same { background: var(--ok-t); color: var(--ok); }
  .chg.note { background: var(--tint-hover); color: var(--muted); font-weight: var(--fw-strong); }
  .opt { font-size: var(--fs-sm); color: var(--muted); }
  .legend { margin: var(--sp-2-5) 0 0 var(--sp-1); font: var(--fs-sm) var(--font, system-ui); color: var(--muted); }
  .legend .m-chg { color: var(--warn); }
  .legend .m-add { color: var(--ok); }
  .legend .m-del { color: var(--fail-text); }
  .went { flex: none; margin: 0; padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--ok-t); color: var(--ok); font-size: var(--fs-sm); }
  .note-large { margin: 0 0 var(--sp-2); padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--warn-t); color: var(--warn); font-size: var(--fs-sm); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  /* border-box: with height 100% and padding the pane was 24 px taller than the room it is in, so what sits at its bottom (the Result lane) ran over the footer. */
  section { box-sizing: border-box; position: relative; display: flex; flex-direction: column; min-height: 0; height: 100%; padding: var(--sp-3); gap: var(--sp-2); }
  /* Nothing in it (the actions are in the strip): no row, no gap. */
  header:not(:has(> *)) { display: none; }
  header { display: flex; gap: var(--sp-1-5) var(--sp-2-5); align-items: center; flex-wrap: wrap; }
  /* A narrow pane with the picker: the picker and the actions share the first line, the rest follows on the second. */
  header.picks { column-gap: var(--sp-1-5); }
  header.picks > :global(*) { order: 3; }
  header.picks > .picker { order: 0; }
  header.picks > .grow { order: 1; }
  header.picks > .acts { order: 2; }
  .grow { flex: 1; }
  .valuepanel { flex: none; max-height: 40%; overflow: auto; border-top: 1px solid var(--line); padding-top: var(--sp-1-5); }
  .valuepanel header { display: flex; align-items: center; gap: var(--sp-1-5); }
  .vtext { margin: var(--sp-1) 0; white-space: pre-wrap; overflow-wrap: anywhere; font: var(--fs-sm)/1.5 var(--mono); -webkit-user-select: text; user-select: text; }
  .picker { display: inline-flex; align-items: center; gap: var(--sp-0-5); }
  .preview { flex: 1; min-height: 0; width: 100%; border: 1px solid var(--line); border-radius: var(--r-md); color-scheme: light; background: Canvas; }
  .ok { color: var(--ok); }
  .bad { color: var(--fail-text); }
  .hops { margin: 0 0 var(--sp-2); padding-left: var(--sp-6); color: var(--muted); font: var(--fs-sm) var(--mono); }
  .err { color: var(--fail-text); margin: 0; }
  .refused { flex: none; display: flex; flex-direction: column; gap: var(--sp-0-5); padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--fail-t); border: 1px solid color-mix(in srgb, var(--fail) 45%, var(--line)); -webkit-user-select: text; user-select: text; }
  .refused .err { white-space: pre-wrap; }
  /* Only the line about the older response, under the card that gives the reason: no red box for a fact told once. */
  .refused.quiet { background: none; border-color: transparent; padding: 0 var(--sp-1); }
  /* Without a failed send the wrapper takes no part in the layout; with one it keeps the pane's column and fades. */
  .prev { display: contents; }
  .prev.stale { display: flex; flex-direction: column; flex: 1; min-height: 0; gap: var(--sp-2); opacity: 0.55; }
  .sel, .diag { -webkit-user-select: text; user-select: text; }
  /* A height of its own, not a share of the strip above the body: that strip is as tall as what is in it. */
  .facts { flex: none; max-height: 11em; overflow: auto; }
  .facts :global(section) { margin-bottom: 0; }
  /* The rows above the body (notes, the header, a comparison, redirects) share 40% of the pane and scroll inside it. */
  .chrome { flex: 0 1 auto; min-height: 0; max-height: 40%; overflow: auto; display: flex; flex-direction: column; gap: var(--sp-2); }
  .chrome > * { flex: none; }
  /* The rows keep their height and .chrome scrolls them. Before: they shrank, and the notes were cut mid-line. */
  .chrome > :global(*) { flex-shrink: 0; }
  .note { font-size: var(--fs-sm); max-height: 12em; overflow: auto; }
  .note summary { color: var(--muted); cursor: default; }
  .note .err { white-space: pre-wrap; }
  /* Flush with the pane's top, as tall as the request's tab bar beside it, so the two line up. */
  .barend { margin-left: auto; flex: none; align-self: center; padding-left: var(--sp-1); }
  .bar { display: flex; align-items: flex-end; height: var(--tabbar-h); box-sizing: border-box; margin: calc(var(--sp-3) * -1) calc(var(--sp-3) * -1) 0; padding: 0 var(--sp-2); border-bottom: 1px solid var(--line); flex: none; }
  .tone { font-size: var(--fs-sm); }
  .tone.run { color: var(--accent); }
  .body { flex: 1; min-height: 0; overflow: auto; }
  .col { display: flex; flex-direction: column; }
  .col .edit { align-self: flex-start; }
  .mono { font: var(--fs-sm)/1.6 var(--mono); -webkit-user-select: text; user-select: text; }
  /* The body in a well of its own, under the row that picks what is shown and how. */
  .well { background: var(--sunk); border: 1px solid var(--line); border-radius: var(--r-lg); padding: var(--sp-2); }
  .sheet { border: 1px solid var(--line); border-radius: var(--r-lg); }
  .pretty :global(.code) { overflow: visible; background: none; border: 0; padding: 0; line-height: 1.6; }
  .ms { border-left: 2px solid var(--line); padding: var(--sp-0-5) var(--sp-2-5); margin: var(--sp-1-5) 0; }
  .mshead { display: flex; gap: var(--sp-2-5); align-items: baseline; flex-wrap: wrap; }
  .mshref { font: var(--fw-strong) var(--fs-sm) var(--mono); }
  .msprop { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 var(--sp-2-5); font-size: var(--fs-sm); padding: var(--sp-0-5) 0; }
  .mskey { color: var(--accent); font-family: var(--mono); flex: none; }
  .msval { flex: 1 0 100%; order: 3; font-family: var(--mono); overflow-wrap: anywhere; color: var(--text); }
  .mstat { color: var(--muted); font-size: var(--fs-sm); margin-left: auto; text-align: right; }
  .mstat.bad { color: var(--fail-text); }
  .viewbar { flex: none; display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1) var(--sp-2); min-height: var(--ctl-h); border-bottom: 1px solid var(--line); }
  .viewbar input { flex: 1 1 0; min-width: 72px; padding: var(--sp-1) var(--sp-2); margin-bottom: var(--sp-1); }
  .viewbar input.narrow { flex: 0 1 190px; }
  .formats { display: flex; flex: none; margin: 0 0 var(--sp-1) auto; }
  .changed { padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: var(--warn-t); color: var(--warn); font-size: var(--fs-xs); font-weight: var(--fw-strong); }
  .hitcount { font-size: var(--fs-sm); white-space: nowrap; }
  .path { color: var(--muted); font: var(--fs-sm) var(--mono); }
  .phase { display: grid; grid-template-columns: 80px 1fr 70px; gap: var(--sp-2); align-items: center; margin: var(--sp-1-5) 0; font-size: var(--fs-sm); }
  .track { background: var(--bg); border-radius: var(--r-sm); height: 10px; }
  .bar2 { background: var(--accent); height: 10px; border-radius: var(--r-sm); }
  .bar2.setup { background: var(--data); }
  .bar2.wait { background: var(--info); }
  .bar2.download { background: var(--ok); }
  .pname { color: var(--muted); }
  .total { border-top: 1px solid var(--line); padding-top: var(--sp-1-5); }
  .total .pname, .total .pms { color: var(--text); font-weight: var(--fw-strong); }
  .pms { color: var(--muted); text-align: right; font: var(--fs-sm) var(--mono); }
  .sum { margin: 0 0 var(--sp-2); font-size: var(--fs-sm); color: var(--muted); display: flex; gap: var(--sp-2-5); }
  .okc { color: var(--ok); font-weight: var(--fw-strong); }
  .badc { color: var(--fail-text); font-weight: var(--fw-strong); }
  /* The hooks as cards, one per heading: a tick for each step on a line that joins the steps of that card only. */
  .cards { position: relative; display: flex; flex-direction: column; gap: var(--sp-2); }
  /* The run's line: centred on the ticks (measured), over the card backgrounds and the headings, and under
     the ticks. */
  .flow { position: absolute; left: calc(var(--flow-x) - 1px); top: var(--flow-top); height: var(--flow-h); width: 2px; background: var(--line); pointer-events: none; }
  /* The green bleeds down the track as the steps pass, and a failed step takes it on in red. */
  .flow .fill { position: absolute; left: 0; top: 0; width: 100%; height: var(--flow-ok); background: var(--ok); transition: height var(--t-slow) var(--ease-out); }
  .flow .fill.bad { top: var(--flow-ok); height: var(--flow-bad); background: var(--fail); }
  .hcard { border: 1px solid var(--line); border-radius: var(--r-lg, 10px); background: var(--panel); overflow: hidden; }
  .hcard.passed { border-color: color-mix(in srgb, var(--ok) 35%, var(--line)); background: color-mix(in srgb, var(--ok) 6%, var(--panel)); }
  .hcard.failed { border-color: color-mix(in srgb, var(--fail) 45%, var(--line)); background: color-mix(in srgb, var(--fail) 7%, var(--panel)); }
  .hcard.off { border-style: dashed; border-color: color-mix(in srgb, var(--warn) 45%, var(--line)); background: color-mix(in srgb, var(--warn) 6%, var(--panel)); }
  .chead { all: unset; box-sizing: border-box; width: 100%; display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2-5); cursor: pointer; position: relative; background: color-mix(in srgb, var(--text) 5%, var(--panel)); border-bottom: 1px solid var(--line); }
  /* The heading paints over the run's line (it is positioned and comes after it), so its hover tint goes over its own opaque colour, not in its place. */
  .chead:hover { background-image: linear-gradient(var(--tint-hover), var(--tint-hover)); }
  .chead:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .chead h5 { margin: 0; }
  .chev { display: grid; color: var(--muted); transition: transform 0.12s; }
  .chev.shut { transform: rotate(-90deg); }
  .hcard .count { margin-left: auto; font-size: var(--fs-sm); color: var(--muted); padding: 0 var(--sp-2); border-radius: var(--r-pill); background: color-mix(in srgb, var(--text) 7%, transparent); }
  .timeline { list-style: none; margin: 0; padding: var(--sp-1-5) var(--sp-2-5); }
  .tl { position: relative; display: flex; align-items: flex-start; gap: var(--sp-2-5); padding: var(--sp-1) 0 var(--sp-2); font-size: var(--fs-sm); border-radius: var(--r-md); transition: background-color var(--t-fast) var(--ease-out); }
  .tl:hover, .tl[data-open] { background: var(--tint-hover); }
  .tl .tick { transition: box-shadow var(--t-base) var(--ease-out), background-color var(--t-base) var(--ease-out), border-color var(--t-base) var(--ease-out); }
  .tl[data-open] .tick { box-shadow: 0 0 0 2px var(--panel), 0 0 0 4px var(--accent); }
  .stline { all: unset; box-sizing: border-box; flex-basis: 100%; display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-2); cursor: pointer; border-radius: var(--r-sm); }
  .stline:focus-visible { outline: 2px solid var(--accent); }
  .stmore { flex-basis: 100%; display: flex; flex-direction: column; gap: var(--sp-0-5); user-select: text; -webkit-user-select: text; }
  .timeline > li:last-child { padding-bottom: var(--sp-1); }
  .tick { flex: none; width: 20px; height: 20px; border-radius: 50%; display: grid; place-items: center; font-size: var(--fs-xs); font-weight: var(--fw-bold); color: var(--muted); border: 2px solid var(--line); background: var(--bg); position: relative; z-index: 2; }
  /* Not run yet: a small dot drawn in the ring. It was the text character ○, which sits off the middle of its box. */
  .tick .idle { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
  .tl.passed .tick { color: var(--on-accent); background: var(--ok); border-color: var(--ok); }
  .tl.failed .tick { color: var(--on-accent); background: var(--fail); border-color: var(--fail); }
  .tl.running .tick { color: var(--accent); border-color: var(--accent); }
  .tl.not-run .tick { color: var(--warn); border-color: var(--warn); }
  /* From an earlier send, not this one: the green of a pass, outlined and not filled. */
  .tl.saved .tick { color: var(--ok); border-color: var(--ok); border-style: dashed; }
  .tl.api .tick { border-radius: var(--r-md); }
  .tl.api .st { color: var(--accent); }
  .what { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; gap: var(--sp-0-5) var(--sp-2); align-items: baseline; padding-top: var(--sp-0-5); }
  .st { font-weight: var(--fw-strong); }
  .edit { margin-top: var(--sp-3); }
  .builtins { margin-top: var(--sp-4); }
  .tl.builtin .tick { border-style: dashed; }
  .tag.paused { color: var(--warn); border-color: color-mix(in srgb, var(--warn) 50%, var(--line)); }
  .tag { font-size: var(--fs-sm); color: var(--muted); border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-1-5); }
  .err.off { color: var(--muted); }
  /* Press to pause the step, or to start it again: in the colour the debugger uses for a pause. */
  .switch { flex: none; display: grid; place-items: center; width: var(--ctl-h-sm, 24px); height: var(--ctl-h-sm, 24px); border: 0; border-radius: var(--r-md); background: var(--raised); color: var(--muted); box-shadow: inset 0 0 0 1px var(--line); cursor: pointer; }
  .switch:hover { color: var(--text); }
  .switch.paused { color: var(--warn); background: var(--warn-t); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--warn) 50%, var(--line)); }
  .compare { margin: var(--sp-1) 0; padding: var(--sp-1-5) var(--sp-2-5); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--panel); font-size: var(--fs-sm); max-height: 12em; overflow: auto; }
  .cmphead { display: flex; align-items: center; gap: var(--sp-2-5); }
  .compare h5 { margin: var(--sp-2) 0 var(--sp-0-5); }
  .compare ul { list-style: none; margin: 0; padding: 0; }
  .compare li { padding: 1px 0; overflow-wrap: anywhere; }
  .compare .mark { display: inline-block; width: 1.2em; font-weight: var(--fw-strong); }
  .compare .added .mark, .compare .added .new { color: var(--ok); }
  .compare .removed .mark, .compare .removed .old { color: var(--fail-text); }
  .compare .changed .mark { color: var(--warn); }
  .hist { margin: 0; padding: var(--sp-1) var(--sp-2); font-size: var(--fs-sm); background: color-mix(in srgb, var(--accent) 14%, transparent); border-radius: var(--r-md); }
  h5 { margin: var(--sp-2) 0 var(--sp-0-5); color: var(--muted); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .diag { color: var(--fail-text); font-size: var(--fs-sm); margin: var(--sp-0-5) 0; }
</style>
