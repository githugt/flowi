// The window's state. Go owns the documents; this holds the latest view of
// each one, pushed by events, plus what only the window knows (tabs).
import { settleEnvironmentSecrets, settleRequestSecrets } from '$lib/secrets/settle'
import { notebookDrafts } from '$lib/notebooks/drafts.svelte'
import { WORKBENCH_NODE, forgetWorkbench } from '$lib/collection/workbenchdraft.svelte'
import type { RunBar } from '$lib/run/runbars'
import { startVisitTracking, workspaceKey } from '$lib/home/lastvisit'
import { Events } from '@wailsio/runtime'
import { noRecorderCounts, noServices, type ServiceState } from './services'
import { onEvent } from './events'
import { forgetNodeUi } from './nodeui'
import { forgetKeptEditors } from '$lib/request/keptEditors'
import { ui } from './ui.svelte'
import { emit } from './bus'
import { latest } from './latest'
import { errorText } from './errors'
import { live } from './live'
import { moved } from '$lib/ui/reorder'
import { dissolved, groupLabel, groupMoved, joined, left, newGroupId, nextColour, nodesOf, pruned, outOf, putIn, restoredOn, savedOf, settled, type SavedGroup, type TabGroup } from './tabgroups'
import { runnerScreen, screens } from './screens'
import { runner } from '$lib/run/runnerstate.svelte'
import { failed, headline, tabTitle } from '$lib/run/runner'
import { chooseCollection, type CollectionChoice } from '$lib/flow/reach'
import { requestOfRow } from '$lib/flow/addtoflow'
import { changesNode } from '$lib/collection/changes'
import { needsNote, type NeedsYouItem } from '$lib/home/home'
import { readDismissedNeeds } from '$lib/home/needsdismissed'
import type { PastedKind } from '$lib/request/paste'
import { EnvironmentService, FlowService, HooksService, PanelsService, PassphraseService, RecorderService, RequestService, RunnerService, SessionService, SettingsService, SystemService, TrashService, WelcomeService, WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import type { ApprovalView, LogAppend, EnvState, HooksView, SettingsView, Panels, EnvView, FlowView, HistoryRow, RunOverview, RunFailing, LiveView, RequestView, RunView, SidebarMemory, Tree, TreeNode } from './types'
import { themeMode } from '$lib/settings/theme'
import { rememberAnimations, rememberTheme } from './themecache'
import { rememberClosed, takeReopen, type ClosedTab } from './closedtabs'
import { settle } from './settle'
import { codeEdits } from '$lib/flow/codeedits.svelte'
import { checkNewPassphrase, newPassphraseProblem } from '$lib/settings/passphrase'
import { inkForChosenAccent } from '$lib/ui/contrast'
import { ClosedSet } from './closedset'
import { copy } from '$lib/ui/clip'
import { sameData, sameRaw } from './same'
import { keepBody, forgetBodyText } from '$lib/response/bodyecho'
import { appendLog } from '$lib/run/panelslog'
import { flowCatalogs } from '$lib/flow/flowcatalogs.svelte'
import { holdingReceived, keepResponse, missingResponse } from './received'
import { helpUrl } from './helplinks'
import { openExternal } from './openurl'
import { quoteFamily } from '$lib/settings/fontfamily'
import type { PaletteContext } from '$lib/menu/commands'
import { planSaveAll, saveAllMessage } from './saveall'
import { SIDEBAR_MODES, loadMode, saveMode, type SidebarMode } from '$lib/tree/sidebar'
import { activeToRestore, loadActive, rememberable, saveActive } from './activetab'
import { openFooterTab } from '$lib/footer/footerdock.svelte'
import { editorKind } from '$lib/footer/footertabs'
import { trashRules } from '$lib/settings/trashsettings'
import { collectionOfAnyRow, envOnEntering, loadPins, pinCaution, savePins, withPin, type Pins } from '$lib/env/envpin'
import { collectionOfTab } from '$lib/flow/reach'

export interface Tab {
  node: string
  label: string
  kind: string
  /** The group the tab is in (`AppState.groups`), if any. The tabs of a group are next to each other. */
  group?: string
}

/** How long Undo stays on a toast after a delete. */
const UNDO_MS = 8000

class AppState {
  tree = $state.raw<Tree | null>(null)
  /** What the sidebar remembers for this person: the starred collections and the recently opened requests and flows. */
  sidebar = $state.raw<SidebarMemory>({ favourites: [], recent: [] })
  /** The questions approve steps of running flows are waiting on, oldest first (the window answers them). */
  approvals = $state.raw<ApprovalView[]>([])
  /** The open request uses {{env.…}} values and no environment is selected: set by MissingBar, which the chip reads to turn amber. */
  envWanted = $state(false)
  tabs = $state<Tab[]>([])
  /** The groups the tabs may be in, in the order of their first tab. A group has at least one tab. */
  groups = $state<TabGroup[]>([])
  active = $state('')
  flows = $state<Record<string, FlowView>>({})
  history = $state<Record<string, HistoryRow[]>>({})
  /** The latest runs of each flow as a line, and the slow-step note: from the same event as history. */
  trends = $state<Record<string, { trend: string; slowNote: string; bars: RunBar[]; steps: Record<string, RunBar[]>; overview?: RunOverview; failing?: RunFailing }>>({})
  requests = $state<Record<string, RequestView>>({})
  /** The connection each message request keeps open, by tree node (the "live" event). */
  lives = $state<Record<string, LiveView>>({})
  envs = $state<Record<string, EnvView>>({})
  /** What is unresolved in each environment, by tree row ("e:" + file); the sidebar's Environments show it. */
  envIssues = $state<Record<string, number>>({})
  /** Which collections each environment is for, by name; an environment that serves them all is not in it. */
  envFor = $state<Record<string, string>>({})
  #envIssuesAsked = 0
  hooks = $state<Record<string, HooksView>>({})
  settings = $state<SettingsView | null>(null)
  // Whether the replayer and the schedule runner are working, kept from their events so the footer can say so after
  // their screen is closed. Both start stopped, and only the person starts them.
  services = $state<ServiceState>(structuredClone(noServices))
  panels = $state.raw<Panels>({ log: [], logSeq: 0, problems: [], summary: '', history: [], opening: '' })
  error = $state('')
  // Whether the request in front puts its response under it (the editor says so), so the footer's layout button knows which way it is.
  responseStacked = $state(false)
  marked = $state<string[]>([])
  /** The row a dragged row would be put before or after (reordering the tree). */
  /** into: the dragged requests go inside the row (a collection or request folder), not beside it. */
  treeDrop = $state<{ id: string; after: boolean; into?: boolean } | null>(null)
  /** Where a Shift-click range of marked rows starts: the row last clicked. */
  markAnchor = $state('')
  /** The words "Find anything" opens with, once; read when it opens, so it is not reactive. */
  findSeed = ''
  /** The command palette (Cmd/Ctrl+Shift+P) is open. */
  paletteOpen = $state(false)
  /** The palette is open as "Find anything" (Cmd/Ctrl+K): the workspace's requests, flows, variables and more, grouped. */
  findMode = $state(false)
  /** Each flow tab's canvas pan and zoom, so switching tabs does not reset it. Not reactive: only the canvas reads it, on mount. */
  canvasViews: Record<string, { x: number; y: number; k: number }> = {}
  /** True once the last session's tabs are back: before that, the tab list is not worth keeping. */
  restored = $state(false)

  // Go repeats the question until it is answered, and the window also asks when it starts: a repeat
  // must not open the dialog again, which would cancel the one showing.
  /** Text pasted into a request's address that PasteOffer offers to fill the request from or import. */
  /** When the sidebar folds by itself: kept in the browser's storage. */
  sidebarMode = $state<SidebarMode>(loadMode(safeStorage()))
  setSidebarMode(mode: SidebarMode) {
    this.sidebarMode = mode
    saveMode(safeStorage(), mode)
    ui.toast(SIDEBAR_MODES.find((m) => m.id === mode)?.title ?? mode)
  }
  pasteOffer = $state<{ node: string; kind: PastedKind; text: string; http: boolean; field: HTMLElement | null } | null>(null)

  /** Asks for the vault passphrase. "create" is a vault being made: the person enters it twice and is told it cannot be recovered. */
  askPassphrase(mode: string = 'unlock', problem = '') {
    if (ui.showing('passphrase') && !problem) return
    const cancel = () => {
      PassphraseService.Cancel()
      ui.toast('Secrets stay locked. Open an environment or the Secrets screen to unlock the vault.')
    }
    if (mode !== 'create') {
      ui.prompt({
        key: 'passphrase',
        title: 'Unlock the vault',
        label: 'Vault passphrase (secrets stay locked without it)',
        initial: '',
        secret: true,
        done: (text) => PassphraseService.Answer(text),
        cancel,
      })
      return
    }
    ui.prompt({
      key: 'passphrase',
      title: 'Create the vault passphrase',
      label: `${problem ? problem + ' ' : ''}Choose a passphrase for your secrets. It cannot be recovered: if you forget it, the saved secrets are lost.`,
      initial: '',
      secret: true,
      done: (first) =>
        ui.prompt({
          key: 'passphrase',
          title: 'Repeat the passphrase',
          label: 'Enter the same passphrase again.',
          initial: '',
          secret: true,
          done: (second) => {
            const result = checkNewPassphrase(first, second)
            if (result === 'ok') PassphraseService.Answer(first)
            else this.askPassphrase('create', newPassphraseProblem(result))
          },
          cancel,
        }),
      cancel,
    })
  }

  /** Asks what is unresolved in each environment; an answer that a newer question has overtaken is dropped. */
  async refreshEnvIssues() {
    const asked = ++this.#envIssuesAsked
    try {
      const states = (await EnvironmentService.States())
      if (asked !== this.#envIssuesAsked) return
      const next: Record<string, number> = {}
      for (const s of states) if (s.issues.length) next['e:' + s.file] = s.count || s.issues.length
      if (!sameData(this.envIssues, next)) this.envIssues = next
      const serves: Record<string, string> = {}
      for (const s of states) if (s.for?.length) serves[s.name] = s.for.join(', ')
      if (!sameData(this.envFor, serves)) this.envFor = serves
    } catch {
      // The sidebar shows no count rather than a wrong one; the hover card and the Secrets screen say what is wrong.
    }
  }

  /** Documents whose tab was closed: late events for them are dropped. */
  #closed = new ClosedSet()
  #fetching = new Set<string>() // requests whose response is being asked for

  /** The one update that carried a response did not reach the window: ask for it. */
  async #fetchResponse(node: string) {
    if (this.#fetching.has(node)) return
    this.#fetching.add(node)
    try {
      const response = await RequestService.Response(node)
      const view = this.requests[node]
      // A newer update may have brought its own response meanwhile.
      if (view && response && missingResponse(view)) this.requests[node] = holdingReceived({ ...view, response })
    } catch (e) {
      this.error = errorText(e)
    } finally {
      this.#fetching.delete(node)
    }
  }

  #reloadingPanels = false

  /** Reads the whole panels view: when a log event does not follow on from the log held. One read at a time. */
  async reloadPanels() {
    if (this.#reloadingPanels) return
    this.#reloadingPanels = true
    try {
      const p = (await PanelsService.State())
      if (p.logSeq >= this.panels.logSeq) this.panels = p
    } catch {
      // the next whole view or log event brings it right
    } finally {
      this.#reloadingPanels = false
    }
  }

  async init() {
    void flowCatalogs.load() // the step popup's list: asked once, not carried by every flow view
    // An event that repeats what is held is dropped: replacing a deep $state with an equal copy wakes every reader.
    onEvent('workspace', (data) => {
      if (!sameRaw(this.tree, data)) this.tree = data as Tree
      void this.refreshEnvIssues()
    })
    // The vault is read to see which secrets hold a value, so the answer comes after the event, not with it.
    onEvent('secrets', () => void this.refreshEnvIssues())
    onEvent('approvals', (data) => (this.approvals = data as ApprovalView[]))
    onEvent('sidebar', (data) => {
      if (!sameRaw(this.sidebar, data)) this.sidebar = data as SidebarMemory
    })
    onEvent('flow', (data) => {
      const v = data
      if (this.#closed.accepts(v.node) && !sameData(this.flows[v.node], v)) this.flows[v.node] = v
    })
    onEvent('open', (data) => {
      const n = this.find(String(data))
      if (n) this.open(n)
    })
    onEvent('authprompt', (data) => (ui.signIn = data))
    onEvent('notice', (data) => ui.toast(data.text, data.level))
    // A delete went to the trash: Undo stays on offer for a while.
    onEvent('deleted', (data) => {
      const { text, ids } = data as { text: string; ids: string[] }
      ui.toast(text, 'info', {
        life: UNDO_MS,
        action: { label: 'Undo', run: () => void TrashService.Undo(ids).then((problem) => problem && ui.toast(String(problem), 'error'), ui.fail) },
      })
    })
    onEvent('clipboard', (data) => {
      void copy(String(data))
    })
    onEvent('request', (data) => {
      const v = data as RequestView
      if (!this.#closed.accepts(v.node)) return
      this.requests[v.node] = holdingReceived(keepBody(keepResponse(v, this.requests[v.node]), this.requests[v.node]))
      if (missingResponse(v)) void this.#fetchResponse(v.node)
    })
    onEvent('live', (data) => {
      const v = data as LiveView
      this.lives[v.node] = v
    })
    onEvent('hooks', (data) => {
      const v = data as HooksView
      this.hooks[v.request] = v
    })
    onEvent('close', (data) => this.close(String(data)))
    onEvent('menu', (data) => this.onMenu(String(data)))
    onEvent('reorder-needs-confirm', (data) => {
      const ask = data as { parent: string; names: string[] }
      ui.confirm('Rewrite the folder file?', 'The folder file has comments. Keeping the new order rewrites it without them.', () => WorkspaceService.Reorder(ask.parent, ask.names, true), 'Rewrite')
    })
    onEvent('quit-requested', (data) => {
      Events.Emit('quit-ack') // tells Go this page is alive: without it a second close quits at once
      const envs = (data as { environments?: number } | null)?.environments ?? 0
      const note = envs ? ' Changes to environments cannot be kept: they are lost either way.' : ''
      ui.unsaved(
        'Unsaved changes',
        `Quit keeps the unsaved changes as a draft: they come back when the flow is opened again.${note}`,
        () => SystemService.QuitKeeping().catch(ui.fail),
        () => SystemService.Quit(),
        { save: 'Quit', discard: 'Quit without saving' },
      )
    })
    onEvent('replayer', (data) => {
      const v = data as { state?: string; addr?: string }
      this.services.replayer = { state: v.state ?? 'stopped', addr: v.addr ?? '' }
    })
    onEvent('recorder', (data) => {
      const v = data as { state?: string; addr?: string; form?: { upstream?: string }; paused?: boolean; counts?: ServiceState['recorder']['counts'] }
      this.services.recorder = { state: v.state ?? 'idle', addr: v.addr ?? '', upstream: v.form?.upstream ?? '', paused: !!v.paused, counts: v.counts ?? noRecorderCounts }
    })
    onEvent('schedules', (data) => {
      const r = (data as { runner?: { state?: string; triggerAddr?: string; upcoming?: unknown[] } }).runner
      this.services.schedules = { state: r?.state ?? 'stopped', triggerAddr: r?.triggerAddr ?? '', upcoming: r?.upcoming?.length ?? 0 }
    })
    onEvent('panels', (data) => {
      if (!sameRaw(this.panels, data)) this.panels = data as Panels
    })
    // Log lines added since: put behind the held log. A line that does not follow on (an event missed) reads the whole view.
    onEvent('panelslog', (data) => {
      const next = appendLog(this.panels, data as LogAppend)
      if (next) this.panels = next
      else void this.reloadPanels()
    })
    // The vault needs its passphrase (no OS keychain holds its key); Go waits for the answer.
    // A question asked before this window listened (a reload) is still open: ask it now.
    // Go repeats the question every two seconds until it is answered, so a window that was not yet listening (a
    // reload) hears it again, with its mode ("create" or "unlock").
    onEvent('passphrase', (data) => this.askPassphrase(data === 'create' ? 'create' : 'unlock'))
    onEvent('environment', (data) => {
      const v = data as EnvView
      if (this.#closed.accepts(v.node) && !sameData(this.envs[v.node], v)) this.envs[v.node] = v
    })
    onEvent('flowrun', (data) => {
      const { node, run } = data as { node: string; run: RunView }
      if (this.#closed.accepts(node) && this.flows[node]) this.flows[node].run = run
    })
    onEvent('flowhistory', (data) => {
      const { node, runs, trend, slowNote, bars, steps, overview, failing } = data as { node: string; runs: HistoryRow[]; trend: string; slowNote: string; bars: RunBar[]; steps: Record<string, RunBar[]>; overview?: RunOverview; failing?: RunFailing }
      if (this.#closed.accepts(node)) {
        if (!sameData(this.history[node], runs)) this.history[node] = runs
        const next = { trend, slowNote, bars, steps, overview, failing }
        if (!sameData(this.trends[node], next)) this.trends[node] = next
      }
    })
    live<SettingsView>('settings', () => SettingsService.State(), (v) => this.applySettings(v), (e) => ui.toast(`Could not load the settings: ${errorText(e)}`, 'error'))
    // The two first calls do not depend on each other. A failure of either is shown, and the session is not
    // restored (so `restored` stays false and the tabs of the last session are not overwritten by an empty window).
    // Before: they ran one after the other, and a rejection ended init() with nothing but a console error.
    try {
      const [panels, tree, sidebar] = await Promise.all([PanelsService.State(), WorkspaceService.Tree(), WorkspaceService.Sidebar()])
      this.panels = panels
      this.tree = tree
      this.sidebar = sidebar
      startVisitTracking(workspaceKey(this.tree)) // reads the moment of the last visit before it writes this one: Home says what happened since
      void this.refreshEnvIssues() // reads the vault: not waited for
      await this.restoreSession()
      this.sweepDrafts()
    } catch (e) {
      this.error = `Could not start: ${errorText(e)}`
    }
  }

  /** The trash rules' values as last seen, and the pass that applies them: set once the window has started. */
  private trashRules = ''
  private sweepNow: (() => Promise<void>) | null = null

  /** The Drafts' rules (unused for long, too many) and the Trash's (kept too long) run once at the start, then every half hour. Open tabs are never moved. */
  private sweepDrafts() {
    // Before: the call was neither awaited nor caught (a failure was an unhandled rejection) and a slow pass could
    // overlap the next one. One pass at a time; a failed pass is tried again at the next tick.
    let running = false
    const sweep = async () => {
      if (running) return
      running = true
      try {
        const moved = Number(await TrashService.Sweep(this.tabRows))
        if (moved > 0) this.toastSwept(moved)
      } catch {
        // housekeeping in the background: nothing to tell the person, the next pass tries again
      } finally {
        running = false
      }
    }
    this.sweepNow = sweep
    void sweep()
    setInterval(sweep, 30 * 60 * 1000)
  }

  /** One toast for what a pass moved, so drafts are not gone from the sidebar without a word. */
  private toastSwept(moved: number) {
    ui.toast(`${moved} ${moved === 1 ? 'draft was' : 'drafts were'} moved to the Trash`, 'info', {
      action: { label: 'Open Trash', run: () => this.openScreen('screen:trash', 'Trash') },
    })
  }

  /** Opens "Find anything" with words already typed. */
  openFind(words: string) {
    this.findSeed = words
    this.findMode = true
    this.paletteOpen = true
  }

  private toggleFind() {
    const close = this.paletteOpen && this.findMode
    this.findMode = !close
    this.paletteOpen = !close
  }

  /** What a menu item (or its shortcut) does. */
  onMenu(action: string) {
    const screen = screens.find((s) => s.menu === action)
    if (screen) return this.openScreen(screen.id, screen.title)
    // Cmd/Ctrl+K opens the search of the whole workspace; pressed again it closes. The sidebar's field is still one
    // command away ("Filter the sidebar"). Before: it only moved the cursor to that field.
    if (action === 'jump') return void this.toggleFind()
    if (action === 'filter-sidebar') return void emit('jump')
    if (action === 'activity') return void emit('activity')
    // The footer's tabs that belong to an editor: the run inspector of a flow, the results of a request.
    if (action === 'show-run-inspector') return void this.showFooterTab('inspector', 'flow', 'Open a flow first: the run inspector shows what its last run did.')
    if (action === 'show-results') return void this.showFooterTab('results', 'request', 'Open a request first: Results show what its checks, extractions and outcomes do with its response.')
    // The palette's Send runs the flow when a flow is in front; Run flow says so without a request to send.
    // The other ways to run the flow in front: a load test, a schedule, once for each row of data.
    if (action === 'load-test' || action === 'schedule-flow') return void (this.flows[this.active] ? this.openRunner(this.active, action === 'load-test' ? 'load' : 'schedule') : ui.toast('Open a flow first.'))
    if (action === 'run-over-data') return void (this.flows[this.active] ? emit('run-over-data') : ui.toast('Open a flow first.'))
    if (action === 'run-flow') return void (this.flows[this.active] ? emit('run') : ui.toast('Open a flow first: Run flow runs the one in front.'))
    if (action === 'send') return void (this.flows[this.active] ? emit('run') : emit('send'))
    if (action.startsWith('panel:')) return void emit('panel', action.slice('panel:'.length))
    // Both name a collection from the open tab (or ask), so they work from the palette with no row to point at.
    if (action === 'build-flow') return void this.forCollection('Build a flow in', (c) => this.buildFlowIn(c))
    if (action === 'review-changes') return void this.forCollection('Review changes of', (c) => this.openScreen(changesNode(c.id), `Changes · ${c.label}`))
    if (action === 'run-in-ci') return void (ui.runInCi = { nodes: this.marked.length ? [...this.marked] : [this.active], env: this.tree?.selected ?? '' })
    if (action === 'save-all') return void this.saveAll()
    if (action === 'toggle-sidebar') return void emit('toggle-sidebar')
    if (action.startsWith('sidebar-mode:')) {
      const mode = action.slice('sidebar-mode:'.length)
      if (mode === 'auto' || mode === 'open' || mode === 'manual') this.setSidebarMode(mode)
      return
    }
    if (action === 'palette') {
      // From "Find anything" the palette's own key switches to the commands; from the commands it closes.
      if (this.paletteOpen && this.findMode) return void (this.findMode = false)
      this.findMode = false
      return void (this.paletteOpen = !this.paletteOpen)
    }
    const link = helpUrl(action)
    if (link) return void openExternal(link)
    if (action === 'shortcuts') return void (ui.shortcuts = !ui.shortcuts)
    const tabNumber = /^tab-([1-9])$/.exec(action)
    if (tabNumber && this.tabs.length) return void (this.active = this.tabs[Math.min(Number(tabNumber[1]), this.tabs.length) - 1].node)
    if (action === 'new-request') return void WorkspaceService.NewScratchRequest()
    if (action === 'new-flow') return void WorkspaceService.NewScratchFlow()
    const i = this.tabs.findIndex((t) => t.node === this.active)
    if (action === 'close-tab' && i >= 0) this.requestClose(this.active)
    if (action === 'reopen-tab') return void this.reopenClosedTab()
    if (action === 'next-tab' && this.tabs.length) this.active = this.tabs[(i + 1) % this.tabs.length].node
    if (action === 'previous-tab' && this.tabs.length) this.active = this.tabs[(i - 1 + this.tabs.length) % this.tabs.length].node
  }

  /** Opens a tab of the footer panel that belongs to the open editor, or says which editor to open first. */
  private showFooterTab(tab: 'inspector' | 'results', kind: 'flow' | 'request', otherwise: string) {
    if (editorKind(this.tabs.find((t) => t.node === this.active)?.kind ?? '') === kind) openFooterTab(tab)
    else ui.toast(otherwise)
  }

  /** Runs `then` for the collection the open tab is about; with several and no tab to say, a menu asks which. */
  private forCollection(verb: string, then: (c: CollectionChoice) => void) {
    const answer = chooseCollection(this.active, this.tree?.roots ?? [])
    if (answer.kind === 'use') return then(answer.collection)
    if (answer.kind === 'none') return void ui.toast('Open or create a collection first.')
    ui.openMenu(window.innerWidth / 2 - 100, 120, answer.from.map((c) => ({ label: `${verb} ${c.label}`, run: () => then(c) })))
  }

  /** The chain builder: for the open request when there is one, else with a picker for the request to reach. */
  private buildFlowIn(c: CollectionChoice) {
    const row = requestOfRow(this.active)
    const mine = row?.collection === c.id ? row : null
    ui.chain = { collection: c.id, request: mine?.id ?? '', label: mine ? (this.find(this.active)?.label ?? '') : '' }
  }

  /** Opens the tabs of the last session. */
  async restoreSession() {
    try {
      const opened: string[] = []
      for (const id of (await SessionService.Restore()) as string[]) {
        const n = this.find(id)
        if (n) {
          await this.open(n, false) // quietly: the tab in front is chosen once, below
          opened.push(n.id)
        }
      }
      const front = activeToRestore(this.tabRows, loadActive())
      if (front && opened.length) this.active = front
      await this.restoreGroups()
    } finally {
      this.restored = true
    }
    if (!this.tabs.length) {
      // The welcome page is for the first launch only; after that the window opens on Home.
      const first = (await SessionService.ShowWelcome()) as boolean
      this.openScreen(first ? 'screen:welcome' : 'screen:home', first ? 'Welcome' : 'Home')
    } else void this.noteNeedsYou()
  }

  /**
   * The window opened on the tabs of the last session, not on Home, so what Home would report (a schedule that failed in the
   * night, a value an environment lacks) would go unseen: a notice says it, with a button that opens Home. Nothing when nothing
   * needs the person, or when they waved it all away.
   * Before: with tabs to restore the window never showed Home, so "Home reports back" reported to nobody.
   */
  private async noteNeedsYou() {
    try {
      const items = ((await WelcomeService.NeedsYou()))?.items ?? []
      const note = needsNote(items, readDismissedNeeds())
      if (note) ui.toast(note, 'warn', { action: { label: 'Open Home', run: () => this.openScreen('screen:home', 'Home') } })
    } catch {
      // a notice on the way in: nothing to tell the person when it cannot be read, Home asks again when it is opened
    }
  }

  /** The window shows every control and detail (appearance.view); otherwise the calmer Simple view. */
  get advanced(): boolean {
    return this.settings?.appearance.view === 'advanced'
  }

  /** Chooses the Simple or Advanced view; it is kept as a setting. */
  setView(v: 'simple' | 'advanced') {
    void SettingsService.Set('appearance.view', v)
  }

  /** Puts the groups of the last session on the tabs that came back. */
  async restoreGroups() {
    try {
      const saved = (await SessionService.RestoreTabGroups()) as SavedGroup[]
      if (!saved.length) return
      const back = restoredOn(this.tabs, saved)
      this.tabs = back.tabs
      this.groups = back.groups
    } catch {
      // the groups are a convenience: without them the tabs are simply not grouped
    }
  }

  /** The groups as they are kept: for the tabs that are restored, with their rows. */
  get groupsToKeep(): SavedGroup[] {
    const rows = new Set(this.tabRows)
    return savedOf(this.tabs, this.groups, (n) => rows.has(n))
  }

  /** The rows of the tabs worth restoring: documents, not screens or editors made from them. */
  get tabRows(): string[] {
    return this.tabs.filter((t) => !t.node.startsWith('screen:') && !t.node.startsWith('hooks:')).map((t) => t.node)
  }

  /** A change of a trash rule (here or in the Trash tab) is applied now, not at the next half hour. */
  noteTrashRules(v: SettingsView) {
    const rules = trashRules(v)
    if (this.trashRules && rules !== this.trashRules) void this.sweepNow?.()
    this.trashRules = rules
  }

  /** Keeps the settings and puts the appearance on the window. */
  applySettings(v: SettingsView) {
    this.settings = v
    this.noteTrashRules(v)
    const a = v.appearance
    const root = document.documentElement
    this.applyTheme(a)
    if (/^#[0-9a-fA-F]{6}$/.test(a.accent)) root.style.setProperty('--accent', a.accent)
    else if (!(a.theme === 'custom' && a.custom?.vars['--accent'])) root.style.removeProperty('--accent')
    // The ink on the accent follows an accent the person chose, so a light accent does not get white text.
    const palette = a.theme === 'custom' ? a.custom?.vars : undefined
    const ink = inkForChosenAccent(a.accent, palette?.['--accent'])
    if (ink) root.style.setProperty('--on-accent', ink)
    else if (!palette?.['--on-accent']) root.style.removeProperty('--on-accent')
    if (a.sendButton && a.sendButton !== 'orange') root.dataset.send = a.sendButton
    else delete root.dataset.send
    root.dataset.view = a.view === 'advanced' ? 'advanced' : 'simple'
    if (a.animations === false) root.dataset.animations = 'off'
    else delete root.dataset.animations
    rememberAnimations(typeof localStorage === 'undefined' ? undefined : localStorage, a.animations !== false)
    if (a.density === 'compact') root.dataset.density = 'compact'
    else delete root.dataset.density
    const family = quoteFamily(a.font ?? '')
    if (family) root.style.setProperty('--font', family)
    else root.style.removeProperty('--font')
    const mono = quoteFamily(a.monoFont ?? '')
    if (mono) root.style.setProperty('--mono', `${mono}, ui-monospace, "SF Mono", Menlo, Consolas, monospace`)
    else root.style.removeProperty('--mono')
    root.style.setProperty('--font-size', `${a.fontSize || 13}px`)
    if (a.hideSensitive) root.dataset.hideSensitive = 'true'
    else delete root.dataset.hideSensitive
  }

  /** CSS variables the custom palette set last, to take away when another theme is chosen. */
  private customVars: string[] = []
  /** Why the custom theme's palette could not be used, "" when it can or is not chosen. */
  paletteProblem = $state('')
  /** The tints of the collection rows (the palette's rainbow), empty for the other themes. */
  rainbow = $state<string[]>([])

  /** Puts the theme on the root. A custom palette that does not read changes nothing: the window keeps the theme it has. */
  private applyTheme(a: SettingsView['appearance']) {
    const root = document.documentElement
    rememberTheme(typeof localStorage === 'undefined' ? undefined : localStorage, a.theme === 'custom' ? (a.custom?.base ?? '') : a.theme)
    this.paletteProblem = a.theme === 'custom' ? (a.customProblem ?? '') : ''
    if (a.theme === 'custom') {
      if (!a.custom) return
      for (const name of this.customVars) root.style.removeProperty(name)
      this.customVars = Object.keys(a.custom.vars)
      for (const [name, value] of Object.entries(a.custom.vars)) root.style.setProperty(name, value ?? null)
      root.dataset.theme = a.custom.base
      root.dataset.mode = themeMode(a.custom.base)
      this.rainbow = a.custom.rainbow
      return
    }
    for (const name of this.customVars) root.style.removeProperty(name)
    this.customVars = []
    this.rainbow = []
    if (a.theme && a.theme !== 'system') {
      root.dataset.theme = a.theme
      root.dataset.mode = themeMode(a.theme)
    } else {
      delete root.dataset.theme
      delete root.dataset.mode
    }
  }

  /** Opens a screen that is not a tree node (settings, import, ...) as a tab. */
  openScreen(id: string, label: string) {
    if (!this.tabs.some((t) => t.node === id)) this.tabs.push({ node: id, label, kind: 'screen' })
    this.active = id
  }

  /** Opens the Run tab for a row of the tree. With a run going, it only shows the tab: starting over would cancel it. */
  async openRunner(row: string, mode: string) {
    const id = runnerScreen.id
    this.openScreen(id, runnerScreen.title)
    if (runner.running) return void ui.toast('A run is going. Stop it, or wait for it to end, to start another.')
    runner.onfinished = (v) => {
      if (this.active === id || !v.result) return
      ui.toast(`Run finished: ${headline(v.result)}`, failed(v.result) ? 'error' : 'info', { action: { label: 'Show', run: () => this.openScreen(id, runnerScreen.title) } })
    }
    await runner.open(row, mode)
    // It starts in the collection's environment, not in whatever the last tab left selected.
    const env = this.environmentForRun(row)
    if (env !== undefined && runner.view && runner.view.env !== env) await runner.call(RunnerService.SetEnv(env))
    const tab = this.tabs.find((t) => t.node === id)
    if (tab && runner.view) tab.label = tabTitle(runner.view.title)
  }

  /**
   * Opens the Run tab on the requests of a group, in tab order, whatever collections they are in. With mode "flow" the form
   * that keeps the list as a flow is what is asked for: it takes the focus.
   */
  async openGroupRunner(id: string, mode: string) {
    const rows = nodesOf(this.tabs, id).filter((n) => this.tabs.find((t) => t.node === n)?.kind === 'request')
    const g = this.groups.find((x) => x.id === id)
    if (!rows.length || !g) return
    const tabId = runnerScreen.id
    this.openScreen(tabId, runnerScreen.title)
    if (runner.running) return void ui.toast('A run is going. Stop it, or wait for it to end, to start another.')
    runner.onfinished = (v) => {
      if (this.active === tabId || !v.result) return
      ui.toast(`Run finished: ${headline(v.result)}`, failed(v.result) ? 'error' : 'info', { action: { label: 'Show', run: () => this.openScreen(tabId, runnerScreen.title) } })
    }
    await runner.openGroup(rows, groupLabel(g, rows.length), mode === 'flow' ? '' : mode)
    const env = this.environmentForRun(rows[0])
    if (env !== undefined && runner.view && runner.view.env !== env) await runner.call(RunnerService.SetEnv(env))
    const tab = this.tabs.find((t) => t.node === tabId)
    if (tab && runner.view) tab.label = tabTitle(runner.view.title)
    if (mode === 'flow') runner.keepFocus = true
  }

  /** The tree node of the environment called name. */
  environmentNode(name: string): TreeNode | undefined {
    return this.tree?.roots.find((r) => r.kind === 'environments')?.children?.find((c) => c.label === name)
  }

  /** Opens environment `name` with a row (not yet saved) for each of vars it lacks, so only the values are left to type. */
  async addEnvironmentRows(name: string, vars: { name: string; secret: boolean }[]) {
    const n = this.environmentNode(name)
    if (!n) return
    const v = (await EnvironmentService.Open(n.id))
    const have = new Set(v.rows.map((r) => r.name))
    const added = vars
      .filter((x) => x.name && !have.has(x.name))
      .map((x) => ({ name: x.name, value: '', secret: x.secret, secretSet: false, override: false, kind: '' as const, provider: '', ref: '' }))
    // Awaited: calls can reach Go in any order, and an Open answered before the
    // new rows would show the environment without them.
    if (added.length) await EnvironmentService.SetRows(n.id, [...v.rows, ...added])
    await this.open(n)
  }

  /** Every tree node by id, rebuilt once per tree change: find is called for every tab in derived values. */
  #byId = $derived.by(() => {
    const map = new Map<string, TreeNode>()
    const walk = (nodes: TreeNode[]) => {
      for (const n of nodes) {
        if (!map.has(n.id)) map.set(n.id, n)
        if (n.children) walk(n.children)
      }
    }
    walk(this.tree?.roots ?? [])
    return map
  })

  /** The tree node with this id, wherever it is in the tree. */
  find(id: string): TreeNode | undefined {
    return this.#byId.get(id)
  }

  isDirty(id: string): boolean {
    return !!(notebookDrafts.isDirty(id) || this.flows[id]?.dirty || codeEdits.has(id) || this.requests[id]?.dirty || this.envs[id]?.dirty || (id.startsWith('hooks:') && this.hooks[id.slice(6)]?.dirty))
  }

  /** Closes the tabs of these rows, for an action that moves or deletes their files. */
  async closeAll(ids: string[]) {
    for (const id of ids) if (this.tabs.some((t) => t.node === id)) await this.close(id)
  }

  // Each click that opens a row starts an "open"; only the newest may choose the tab to show.
  // Before: the last answer won, not the last click, so a slow request opened after a fast flow took the focus back.
  #opens = latest()

  /** Opens a document in a tab; `activate` false opens it behind the one in front (the restore of a session). */
  async open(n: TreeNode, activate = true) {
    const current = this.#opens()
    this.error = ''
    this.#closed.reopen(n.id)
    if (n.kind === 'flow') {
      try {
        this.flows[n.id] = (await FlowService.Open(n.id))
      } catch (e) {
        this.error = errorText(e)
        return
      }
    } else if (n.kind === 'request') {
      try {
        const before = this.requests[n.id]
        const opened = holdingReceived((await RequestService.Open(n.id)))
        // The code snippet is made a moment after the request opens, and its event can reach the window before the answer to Open does. That
        // event holds the newer view (the snippet's text), so a first open keeps it instead of putting the older one, with an empty snippet, over it.
        // Before: the Code tab and the URL bar's code button showed nothing until the format was changed.
        if (before !== undefined || this.requests[n.id] === undefined) this.requests[n.id] = opened
      } catch (e) {
        this.error = errorText(e)
        return
      }
    } else if (n.kind === 'environment') {
      try {
        await PassphraseService.Unlock() // the user turns to secrets: a cancelled passphrase may be asked again
        this.envs[n.id] = (await EnvironmentService.Open(n.id))
      } catch (e) {
        this.error = errorText(e)
        return
      }
    } else {
      return // groups and collections only expand
    }
    if (!this.tabs.some((t) => t.node === n.id)) this.tabs.push({ node: n.id, label: n.label, kind: n.kind })
    if (activate && current()) this.active = n.id
    // What is opened on purpose is what Recent lists; the tabs a restored session brings back are not.
    if (activate && (n.kind === 'request' || n.kind === 'flow')) WorkspaceService.NoteOpened(n.id).catch(ui.fail)
  }

  /** Opens the hooks editor of an open request as a tab of its own. */
  async openHooks(request: string, label: string) {
    try {
      const v = (await HooksService.Open(request))
      this.hooks[request] = v
      for (const row of [v.pre, v.post]) {
        this.#closed.reopen(row)
        this.flows[row] = (await FlowService.Open(row))
      }
    } catch (e) {
      ui.fail(e)
      return
    }
    const id = 'hooks:' + request
    if (!this.tabs.some((t) => t.node === id)) this.tabs.push({ node: id, label: `Hooks · ${label}`, kind: 'hooks' })
    this.active = id
  }

  /** Moves a tab to where another one is (dragging tabs to reorder them). */
  /** Moves a tab to index `to` of the tab list. */
  moveTabTo(node: string, to: number) {
    const from = this.tabs.findIndex((t) => t.node === node)
    const next = moved(this.tabs, from, to)
    if (next !== this.tabs) this.tabs = next
  }

  /** Moves a tab to index `to` of the tab list, as a drag does: it joins the group it is dropped in, or leaves its own. `atEnd`: dropped past the last tab drawn. `out`: dropped on a tab of no group. */
  dropTab(node: string, to: number, atEnd = false, into = '', out = false) {
    this.moveTabTo(node, to)
    // Dropped on a tab that is in no group: it is out of its own, even when that tab is next to the group's edge.
    if (out) {
      this.tabs = outOf(this.tabs, node)
      return this.#prune()
    }
    // Dropped on a tab of a group: it joins that group at the place it was dropped, edges included.
    if (into && this.groups.some((g) => g.id === into)) {
      this.tabs = putIn(this.tabs, node, into)
      return this.#prune()
    }
    this.tabs = settled(this.tabs, node)
    // Past the last tab of the bar is out of a group: that is how a group at the end of the bar is left by dragging.
    if (atEnd && this.tabs[this.tabs.length - 1]?.node === node) this.tabs = left(this.tabs, node)
    this.#prune()
  }

  #prune() {
    const kept = pruned(this.groups, this.tabs)
    if (kept.length !== this.groups.length) this.groups = kept
  }

  /** Puts a tab in a new group (named and coloured by the next free colour) and returns its id. */
  groupTab(node: string): string {
    const id = newGroupId(this.groups.map((g) => g.id))
    this.groups = [...this.groups, { id, name: '', colour: nextColour(this.groups), collapsed: false }]
    this.tabs = joined(this.tabs, node, id)
    this.#prune()
    return id
  }

  /** Puts a tab at the end of a group. */
  addToGroup(node: string, id: string) {
    if (!this.groups.some((g) => g.id === id)) return
    this.tabs = joined(this.tabs, node, id)
    this.#prune()
  }

  removeFromGroup(node: string) {
    this.tabs = left(this.tabs, node)
    this.#prune()
  }

  /** Changes a group's name, colour or whether it is folded. */
  setGroup(id: string, change: Partial<Pick<TabGroup, 'name' | 'colour' | 'collapsed'>>) {
    this.groups = this.groups.map((g) => (g.id === id ? { ...g, ...change } : g))
  }

  /** Takes the tabs out of a group; they stay open. */
  ungroup(id: string) {
    this.tabs = dissolved(this.tabs, id)
    this.#prune()
  }

  /** Moves a group, as one, to index `to` of the tabs that are not in it. */
  dropGroup(id: string, to: number) {
    this.tabs = groupMoved(this.tabs, id, to)
    this.#prune()
  }

  /** Closes every tab of a group; one with unsaved edits asks first, as it does alone. */
  async closeGroup(id: string) {
    for (const node of nodesOf(this.tabs, id)) await this.requestClose(node)
  }

  /** Closes a tab, asking first when its document has unsaved edits. */
  async requestClose(node: string) {
    if (node === runnerScreen.id && runner.running) return ui.confirm('Stop the run?', 'Closing this tab cancels the run that is going.', () => void this.close(node), 'Stop and close')
    if (node === 'screen:record' && this.services.recorder.state === 'review') {
      // A recording waiting to be reviewed lives in Go, so closing its tab must say what becomes of it. Before: the tab
      // closed and the recording stayed, so the Record tab opened again on the same review, and an empty one could not be left.
      const discard = () => {
        void RecorderService.Discard()
        void this.close(node)
      }
      if (this.services.recorder.counts.requests === 0) return discard()
      return ui.confirm('Discard this recording?', 'Closing this tab throws away what was recorded. Nothing has been kept in a collection yet.', discard, 'Discard and close', true)
    }
    if (!this.isDirty(node)) return this.close(node)
    const label = this.tabs.find((t) => t.node === node)?.label ?? 'this tab'
    ui.unsaved(
      'Unsaved changes',
      `${label} has changes that are not saved.`,
      async () => {
        await this.save(node)
        // Before: the tab closed as soon as Save returned, but the write finishes later, so a failed save lost the edits.
        // Wait for the answer, and close only when the edits are saved.
        // The views are replaced as events arrive, so look the view up again each time.
        const view = () => (this.flows[node] ?? this.requests[node] ?? this.envs[node] ?? (node.startsWith('hooks:') ? this.hooks[node.slice(6)] : undefined)) as { error?: string; needsDrop?: boolean } | undefined
        await settle(() => !this.isDirty(node) || !!view()?.error || !!view()?.needsDrop)
        if (!this.isDirty(node)) return this.close(node)
        ui.toast(view()?.error ? `Not saved: ${view()?.error}. The tab stays open.` : 'Not saved. The tab stays open so the edits are not lost.', 'error')
      },
      () => this.close(node),
    )
  }

  /** Saves every open document with unsaved edits; a draft without a place is left for its own Save. */
  async saveAll() {
    const plan = planSaveAll(
      this.tabs.map((t) => t.node),
      (n) => this.isDirty(n),
      (n) => !!this.requests[n]?.inScratch,
    )
    for (const node of plan.save) await this.save(node)
    ui.toast(saveAllMessage(plan))
  }

  /** Saves the document of a tab. */
  async save(node: string) {
    if (this.flows[node]) {
      if (!(await codeEdits.settle(node))) return // typed code with problems stays for the person to fix
      await FlowService.Save(node)
    } else if (this.requests[node]) {
      if (!this.requests[node].inScratch && !(await settleRequestSecrets(node))) return
      await RequestService.Save(node)
    }
    else if (this.envs[node]) {
      if (await settleEnvironmentSecrets(node)) await EnvironmentService.Save(node)
    }
    else if (node.startsWith('hooks:')) await HooksService.Save(node.slice(6))
    else if (notebookDrafts.has(node)) {
      try {
        await notebookDrafts.save(node)
      } catch (e) {
        ui.toast(`Not saved: ${errorText(e)}`, 'error')
      }
    }
  }

  /** The documents whose tab was closed, newest first (Ctrl+Shift+T). */
  #reopenable: ClosedTab[] = []

  /** Brings back the tab closed last that is still in the tree and not open. */
  async reopenClosedTab() {
    const got = takeReopen(this.#reopenable, (id) => !this.tabs.some((t) => t.node === id) && !!this.find(id))
    if (!got) return
    this.#reopenable = got.rest
    const n = this.find(got.tab.node)
    if (n) await this.open(n)
  }

  async close(node: string) {
    const i = this.tabs.findIndex((t) => t.node === node)
    if (i < 0) return
    this.#reopenable = rememberClosed(this.#reopenable, { node, kind: this.tabs[i].kind })
    this.tabs.splice(i, 1)
    this.#prune()
    if (node === runnerScreen.id) runner.forget()
    if (node === WORKBENCH_NODE) forgetWorkbench()
    this.#closed.close(node)
    forgetNodeUi(node)
    notebookDrafts.forget(node)
    forgetKeptEditors(node + ':')
    if (node.startsWith('hooks:')) {
      const request = node.slice('hooks:'.length)
      const h = this.hooks[request]
      await HooksService.Close(request)
      if (h) this.#closed.close(h.pre, h.post)
      if (h) for (const row of [h.pre, h.post]) delete this.flows[row]
      delete this.hooks[request]
    }
    if (this.flows[node]) {
      await FlowService.Close(node)
      delete this.flows[node]
    }
    if (this.envs[node]) {
      await EnvironmentService.Close(node)
      delete this.envs[node]
    }
    if (this.requests[node]) {
      await RequestService.Close(node)
      forgetBodyText(node)
      delete this.requests[node]
    }
    if (this.active === node) this.active = this.tabs[Math.max(0, i - 1)]?.node ?? ''
  }

  /** The environment each collection is pinned to: a choice of this machine (lib/env/envpin). */
  envPins = $state<Pins>(loadPins(safeStorage()))
  /** The environment chosen for a pinned collection since the window opened: it is used until the window closes, so a request is not put back on the pin. */
  private envOfSession: Pins = {}
  private envCollection = ''

  /** The collection the open tab is about; '' for a screen. */
  get activeCollection(): string {
    return collectionOfTab(this.active)
  }

  /** The open collection's name for the picker; '' when no tab belongs to one. */
  get activeCollectionLabel(): string {
    const id = this.activeCollection
    return id ? (this.tree?.roots.find((r) => r.kind === 'collection' && r.id === 'c:' + id)?.label ?? '') : ''
  }

  /** Chooses the environment for sends; in a pinned collection the choice also stands for it until the window closes. */
  selectEnvironment(name: string) {
    const c = this.activeCollection
    if (c && this.envPins[c]) this.envOfSession[c] = name
    return WorkspaceService.SelectEnvironment(name)
  }

  /** Brings the pinned environment up when another collection comes to the front (see lib/env/envpin). */
  followPin() {
    const c = this.activeCollection
    if (!c || c === this.envCollection || !this.tree) return
    this.envCollection = c
    const want = envOnEntering(c, this.envPins, this.envOfSession, this.tree.environments, this.tree.selected)
    if (want !== undefined) void WorkspaceService.SelectEnvironment(want)
  }

  /** Pins `name` to the open collection and switches to it; a protected one asks first, since it would be the one on every opening. */
  pinEnvironment(name: string) {
    const c = this.activeCollection
    if (!c) return
    const caution = pinCaution(name, this.tree?.protected ?? [], this.activeCollectionLabel || 'the collection')
    const pin = () => {
      this.envPins = withPin(this.envPins, c, name)
      savePins(safeStorage(), this.envPins)
      this.envOfSession[c] = name
      void WorkspaceService.SelectEnvironment(name)
    }
    if (caution) ui.confirm(`Pin ${name}?`, caution, pin, 'Pin')
    else pin()
  }

  unpinEnvironment() {
    const c = this.activeCollection
    if (!c) return
    this.envPins = withPin(this.envPins, c, '')
    delete this.envOfSession[c]
    savePins(safeStorage(), this.envPins)
  }

  /** The environment a run of `row` starts in: its collection's (the pin, or what was chosen for it this session), else the one in use. */
  environmentForRun(row: string): string | undefined {
    const c = collectionOfAnyRow(row)
    return c && this.tree ? envOnEntering(c, this.envPins, this.envOfSession, this.tree.environments) : undefined
  }

  /** What the palette needs to know to offer environments, themes and Send. */
  paletteContext(): PaletteContext {
    const themeField = this.settings?.groups.flatMap((g) => g.fields).find((f) => f.name === 'appearance.theme')
    return {
      environments: this.tree?.environments ?? [],
      selected: this.tree?.selected ?? '',
      themes: themeField?.enum ?? [],
      theme: String(themeField?.value ?? ''),
      canSend: !!this.requests[this.active],
      canInspect: !!this.flows[this.active],
      flowName: this.tabs.find((t) => t.node === this.active)?.label,
      selectEnvironment: (n) => void this.selectEnvironment(n),
      setTheme: (n) => void SettingsService.Set('appearance.theme', n),
      hideSensitive: !!this.settings?.appearance.hideSensitive,
      setHideSensitive: (on) => void SettingsService.Set('ui.hide_sensitive', String(on)),
      advanced: this.advanced,
      setView: (v) => this.setView(v),
    }
  }
}

export const app = new AppState()

/** The browser's storage, or one that keeps nothing when it is blocked. */
function safeStorage(): { getItem(k: string): string | null; setItem(k: string, v: string): void } {
  try {
    return localStorage
  } catch {
    return { getItem: () => null, setItem: () => {} }
  }
}
