<script lang="ts">
  import { MIN_K } from '$lib/canvas/canvasgestures.svelte'
  import Banner from '../display/Banner.svelte'
  import { dense } from '$lib/app/dense'
  import { modalOpen } from '$lib/ui/modal'
  import { SKIP_LABEL } from '$lib/flow/skipwords'
  import { codeEdits } from '$lib/flow/codeedits.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Icon from '../display/Icon.svelte'
  import Status from '../display/Status.svelte'
  import { withShortcut } from '$lib/keys/shortcuttip'
  import { isMac } from '$lib/menu/commands'
  import Segmented from '../ui/Segmented.svelte'
  import { relayoutLabel, relayoutNote } from '$lib/canvas/relayout'
  import { isLetter } from '$lib/keys/keymatch'
  import { openStepTarget } from '$lib/flow/opentarget'
  import RunExplainer from './RunExplainer.svelte'
  import PastRuns from './PastRuns.svelte'
  import FlowDock from './FlowDock.svelte'
  import { timelineRows } from '$lib/run/timeline'
  import TimingChart from './TimingChart.svelte'
  import { runTime } from '$lib/run/explainer'
  import { baselineIndex } from '$lib/run/lastgreen'
  import type { RunInspection } from '$lib/run/runinspect'
  import Button from '../ui/Button.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import { tick, untrack } from 'svelte'
  import { emit } from '$lib/app/bus'
  import { confirmDeleteSteps } from '$lib/flow/flowDelete'
  import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { DiskDiff } from '$lib/collection/diskdiff'
  import { flowCatalogs } from '$lib/flow/flowcatalogs.svelte'
  import type { FlowView, GroupBox, SavedRunView, Slot, StepChoice, WireChoices } from '$lib/app/types'
  import { LIVE, backToLive, closeRunPanel, inspectorOpen, openRunPanel, runPanelsOf, shownRunOf, toggleInspector, toggleRunPanel, toggleShownRun } from '$lib/run/runpanels.svelte'
  import { registerFlowActions } from '$lib/flow/flowactions'
  import Canvas from './Canvas.svelte'
  import type { CanvasActions, DragInfo, GroupOp } from '$lib/canvas/canvasactions'
  import { copy, paste } from '$lib/ui/clip'
  import { pasteNote } from '$lib/flow/pastenote'
  import { addedSteps, followRun, runningStep, setFollowRun } from '$lib/canvas/canvasfollow.svelte'
  import { clipAction } from '$lib/flow/flowkeys'
  import SidePanel from '../step/SidePanel.svelte'
  import RunMenu from '../run/RunMenu.svelte'
  import RunTimeline from '../run/RunTimeline.svelte'
  import StepsPanel from './StepsPanel.svelte'
  import WrapBar from './WrapBar.svelte'
  import { showWrapBar } from '$lib/canvas/wrapbar'
  import CodeView from './CodeView.svelte'
  import FileBanner from '../shell/FileBanner.svelte'
  import Chips from './Chips.svelte'
  import SkipChip from './SkipChip.svelte'
  import DebugBar from './DebugBar.svelte'
  import FlowTools from './FlowTools.svelte'
  import Problem from '../display/Problem.svelte'
  import { ui, type MenuItem } from '$lib/app/ui.svelte'
  import { app } from '$lib/app/app.svelte'
  import StatusIcon from '../display/StatusIcon.svelte'
  import VarsBar from '../env/VarsBar.svelte'
  import StepPopup from './StepPopup.svelte'
  import IOEditor from '../step/IOEditor.svelte'
  import { withRouteByStatus, withoutStrayLoopControl } from '$lib/flow/popup'
  import CaseEditor from '../step/CaseEditor.svelte'
  import RowEditor from '../step/RowEditor.svelte'
  import WirePanel from './WirePanel.svelte'
  import OutputDock from '../step/OutputDock.svelte'
  import { errorText } from '$lib/app/errors'

  let { view, embedded = false }: { view: FlowView; embedded?: boolean } = $props()
  let canvas = $state<Canvas>()
  // The cards show how each step did in the saved runs, so they are read when the flow opens and after each run, not only
  // with the Runs tab. A derived, since Go sends a whole new view on every event.
  const runGoing = $derived(view.run.running)
  $effect(() => {
    void runGoing
    void FlowService.LoadHistory(node)
  })
  let code = $state<CodeView>()
  let mode = $state<'canvas' | 'code'>('canvas')
  let slot = $state<Slot | null>(null)

  const node = $derived(view.node)

  // A value wire dropped from one step onto another: the choices of what to take and where to put it, or why not.
  let wire = $state<{ from: string; to: string; x: number; y: number; choices: WireChoices } | null>(null)
  async function onData(from: string, to: string, x: number, y: number) {
    try {
      const choices = (await FlowService.WireChoices(node, from, to))
      if (choices.reason) ui.toast(choices.reason)
      else wire = { from, to, x, y, choices }
    } catch (e) {
      ui.toast(errorText(e))
    }
  }

  // Viewing leaves the whole window to the graph; Edit brings the palette and lets steps be moved and linked.
  // A flow without steps starts in Edit, the hook editors (embedded) are always editing.
  // Written to by the toggle; a new node resets it, a view update of the same node does not.
  let editMode = $derived.by(() => {
    void node
    return untrack(() => view.diagram.units.length === 0)
  })
  const editing = $derived(embedded || editMode)
  // Typed code in the Code view that is not applied yet counts: Save applies it first.
  const unsaved = $derived(view.dirty || codeEdits.has(node))

  // Steps the last run failed at; the chip in the header points at them, and a run that ends in a failure shows the first.
  let savedRuns = $state<Record<string, SavedRunView>>({})
  // While a saved run is drawn on the canvas, the colours, the results and the failure chip are that run's.
  const shown = $derived(shownRunOf(node))
  const shownRun = $derived(shown ? savedRuns[shown] : undefined)
  const statuses = $derived(shown ? (shownRun?.statuses ?? {}) : view.run.statuses)
  const results = $derived(shown ? (shownRun?.results ?? {}) : view.run.results)
  const through = $derived(shown ? [] : view.run.through)
  const failedSteps = $derived(shown ? (shownRun?.failedSteps ?? []) : view.run.failedSteps)
  let failIndex = 0
  // The run's waterfall: offered when a finished run has at least two steps to compare.
  // The steps as a list: for a long flow whose canvas is thousands of pixels wide.
  // Each is opened from the More menu (the run just made) or from the Runs tab (any saved run), and shows that run.
  const panels = $derived(runPanelsOf(node))
  const canShowTimeline = $derived(!view.run.running && (view.run.timeline?.length ?? 0) > 1)
  const asked = new Set<string>()
  $effect(() => {
    for (const id of [panels.steps, panels.timeline, shown]) {
      if (!id || id === LIVE || asked.has(id)) continue
      asked.add(id)
      FlowService.RunSteps(node, id)
        .then((r) => (savedRuns[id] = r))
        .catch((e) => {
          asked.delete(id)
          for (const p of ['steps', 'timeline'] as const) if (panels[p] === id) closeRunPanel(node, p)
          if (shown === id) backToLive(node)
          ui.fail(e)
        })
    }
  })
  // A run that is cleared takes its panels with it.
  $effect(() => {
    const list = app.history[node]
    if (!list) return
    for (const p of ['steps', 'timeline', 'inspector'] as const) {
      const id = untrack(() => runPanelsOf(node)[p])
      if (id && id !== LIVE && !list.some((r) => r.id === id)) closeRunPanel(node, p)
    }
    const on = untrack(() => shownRunOf(node))
    if (on && !list.some((r) => r.id === on)) backToLive(node)
  })
  // A new run begins: the canvas goes live again, so the run being made is the one on it.
  $effect(() => {
    if (view.run.running && untrack(() => shownRunOf(node))) backToLive(node)
  })
  const runLabel = (id: string | null) => (id && id !== LIVE ? (app.history[node] ?? []).find((r) => r.id === id)?.label ?? '' : '')
  function showStep(id: string) {
    FlowService.Select(node, id)
    mode = 'canvas'
    canvas?.reveal(id)
  }
  // A click on a step selects it, for the run inspector in the footer and the side panel too, and a pick there selects it on
  // the canvas. A click on the empty canvas or Esc never gets here: the canvas only closes the box of the step then, so the step
  // stays selected and what shows it keeps showing it.
  // Before: they let go of the selection, and the inspector and the side panel lost the step.
  const selectOnCanvas = (step: string, additive: boolean) => (additive ? FlowService.ToggleSelect(node, step) : FlowService.Select(node, step))
  let dismissedError = $state('')
  function showFailure() {
    if (!failedSteps.length) return
    const id = failedSteps[failIndex++ % failedSteps.length]
    FlowService.Select(node, id)
    mode = 'canvas'
    canvas?.reveal(id)
  }
  // The canvas goes to a step that was just added, pasted or duplicated, and with "Follow the run" to the step a run is at,
  // so neither lands out of sight. A step already on screen leaves the view where it is.
  let knownSteps: Set<string> | null = null
  $effect(() => {
    const ids = view.diagram.units.flatMap((u) => u.nodes)
    const fresh = addedSteps(knownSteps, ids)
    knownSteps = new Set(ids)
    const last = fresh[fresh.length - 1]
    if (last && mode === 'canvas') void tick().then(() => canvas?.reveal(last))
  })
  $effect(() => {
    const at = followRun.on && view.run.running ? runningStep(view.run.statuses) : ''
    if (at && mode === 'canvas') canvas?.ensureVisible(at)
  })
  // A step picked in the Code view or the side panel is brought into view.
  let lastSelected = ''
  $effect(() => {
    const id = view.selected
    if (id && id !== lastSelected && mode === 'canvas') untrack(() => canvas?.ensureVisible(id))
    lastSelected = id
  })
  let wasRunning = false
  // A re-run from a saved run: the inspector follows the run it made, as it does for the run this window made.
  let reranFromSaved = false
  function rerunFrom(step: string, vars: Record<string, string>, from?: string) {
    reranFromSaved = !!from
    void runner?.runPartEdited(step, vars, from)
  }

  // The failure panel under the canvas: the run on show (this window's last, or a saved one drawn on the canvas) read against
  // the last passing run. Go does the reading (FlowService.InspectRun); this holds its answer for the panel and the cards.
  // Before: the explanation was in the footer's run inspector, which opened by itself on a failure and took the canvas's room.
  const explainedRun = $derived(shown ?? view.run.runId ?? '')
  const historyRows = $derived(app.history[node] ?? [])
  const explainedAt = $derived(historyRows.findIndex((r) => r.id === explainedRun))
  const greenAt = $derived(baselineIndex(historyRows, explainedAt))
  const greenRow = $derived(greenAt >= 0 ? historyRows[greenAt] : null)
  const explaining = $derived(!embedded && !view.run.running && failedSteps.length > 0 && !!explainedRun && explainedAt >= 0)
  let inspection = $state<RunInspection | null>(null)
  let explainHidden = $state('')
  const explainerShown = $derived(explaining && !!inspection && explainHidden !== explainedRun)
  const timing = $derived(view.run.running ? [] : shown ? (shownRun?.timeline ?? []) : (view.run.timeline ?? []))
  let explainLatest = 0
  let listedFor = ''
  $effect(() => {
    // A run that was just made is in the list a moment later.
    if (!embedded && explainedRun && explainedAt < 0 && !view.run.running && listedFor !== explainedRun) {
      listedFor = explainedRun
      void FlowService.LoadHistory(node)
    }
  })
  $effect(() => {
    if (!explaining) {
      inspection = null
      return
    }
    const id = explainedRun
    const base = greenRow?.id ?? ''
    const mine = ++explainLatest
    FlowService.InspectRun(node, id, base).then(
      (v) => {
        if (mine === explainLatest) inspection = v
      },
      (e) => {
        if (mine === explainLatest) {
          inspection = null
          ui.toast(`Could not read the run: ${errorText(e)}`, 'error')
        }
      },
    )
  })
  // Steps that passed but read or sent something different from the last passing run: the canvas draws them amber.
  const differing = $derived(greenRow && inspection ? inspection.steps.filter((s) => s.changed && !s.failed).map((s) => s.id) : [])
  function rerunFromPanel(step: string) {
    const isLast = !shown && explainedRun === view.run.runId
    rerunFrom(step, {}, isLast ? undefined : explainedRun)
  }
  // The inspector is in the footer, so its "Edit and re-run" reaches the run menu through here.
  $effect(() => {
    if (embedded) return
    return registerFlowActions(node, {
      rerun: rerunFrom,
    })
  })
  $effect(() => {
    const running = view.run.running
    if (wasRunning && !running && reranFromSaved) {
      reranFromSaved = false
      if (!embedded && view.run.runId) openRunPanel(node, 'inspector', LIVE)
    }
    if (wasRunning && !running && failedSteps.length) {
      failIndex = 0
      showFailure()
      explainHidden = ''
    }
    wasRunning = running
  })

  const help = 'Drag a step onto a line or between steps to move it there, or into empty space to place it freely · drag one card out of a strip to reorder it · drag from a port to a step to add needs · Shift-click or Ctrl+A selects several · Ctrl+C and Ctrl+V copy and paste steps · Delete removes · scroll wheel or pinch to zoom, Ctrl+scroll to move the view'

  function moreMenu(e: MouseEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    ui.openMenu(r.left - 160, r.bottom + 4, [
      // The run just made: the steps as a list, and when each step ran. Any saved run is opened from the Runs tab.
      { label: 'Inspect the last run', checked: inspectorOpen(node, LIVE), disabled: !view.run.runId && panels.inspector !== LIVE, run: () => toggleInspector(node, LIVE) },
      { label: 'Steps of the last run', checked: panels.steps === LIVE, run: () => toggleRunPanel(node, 'steps', LIVE) },
      { label: 'Timeline of the last run', checked: panels.timeline === LIVE, disabled: !canShowTimeline && panels.timeline !== LIVE, run: () => toggleRunPanel(node, 'timeline', LIVE) },
      { separator: true, label: '', run: () => {} },
      { label: 'Follow the run', checked: followRun.on, run: () => setFollowRun(!followRun.on) },
      { label: 'Fit to window', run: () => canvas?.fit(MIN_K) },
      {
        label: relayoutLabel(view.selection.length),
        run: () => {
          ui.toast(relayoutNote(view.selection.length, view.diagram.units.reduce((n, u) => n + u.nodes.length, 0)))
          return FlowService.Relayout(node)
        },
      },
      { separator: true, label: '', run: () => {} },
      {
        label: 'Copy as Mermaid',
        run: async () => {
          void copy((await FlowService.Mermaid(node)) as string, 'as a Mermaid flowchart')
        },
      },
      {
        label: 'Save as blueprint…',
        disabled: view.dirty,
        run: () =>
          ui.prompt({
            title: 'Save as blueprint',
            label: 'Blueprint name',
            initial: view.name,
            done: (name) => FlowService.SaveAsBlueprint(node, name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'blueprint', name),
          }),
      },
      { separator: true, label: '', run: () => {} },
      { label: 'Keys and gestures', run: () => ui.toast(help) },
    ])
  }

  // Select all, copy and paste of steps: the text on the clipboard is the code view's form, so it also goes to a chat.
  async function clipKey(action: 'selectAll' | 'copy' | 'paste') {
    try {
      if (action === 'selectAll') await FlowService.SelectAll(node)
      else if (action === 'copy') void copy((await FlowService.CopySteps(node, view.selection)) as string, view.selection.length === 1 ? 'the step' : 'the steps')
      else {
        const text = await paste()
        if (text === null) return ui.toast('Could not read the clipboard here.')
        const pasted = await FlowService.PasteSteps(node, text)
        ui.toast(pasteNote(pasted.ids.length, pasted.unmatched, pasted.byName))
      }
    } catch (e) {
      ui.toast(errorText(e))
    }
  }

  let root = $state<HTMLDivElement>()
  function onkeydown(e: KeyboardEvent) {
    // Every open flow listens on the window: only the one on screen answers.
    if (!root?.offsetParent) return
    // A dialog is open: the keys belong to it. Before, Delete here still removed the selected step behind the dialog.
    if (modalOpen()) return
    const mod = e.metaKey || e.ctrlKey
    const target = e.target as HTMLElement
    const typing = target?.matches?.('input, textarea, select') || target?.isContentEditable
    const clip = mod ? clipAction(e, { typing: !!typing, editing, selected: view.selection.length, textSelected: !!window.getSelection()?.toString() }) : null
    if (e.key === '/' && !mod && !typing && mode === 'canvas' && !popup) {
      e.preventDefault()
      editMode = true
      openPopup(window.innerWidth / 2 - 180, 120, null)
    } else if (mod && isLetter(e, 'z') && !typing) {
      e.preventDefault()
      e.shiftKey ? FlowService.Redo(node) : FlowService.Undo(node)
    } else if (clip) {
      e.preventDefault()
      void clipKey(clip)
    } else if (mod && isLetter(e, 'g') && !typing && editing && view.selection.length > 1) {
      e.preventDefault()
      void groupSelected()
    } else if (mod && e.key === 'Enter' && !e.shiftKey && !e.altKey && !embedded) {
      // Before: a flow had no run key; Send's Ctrl+Enter did nothing here. Held down it repeats: that is not a second run.
      e.preventDefault()
      if (!e.repeat) emit('run')
    } else if (mod && isLetter(e, 's') && !embedded) {
      e.preventDefault()
      void app.save(node)
    } else if ((e.key === 'Delete' || e.key === 'Backspace') && view.selection.length && !typing) {
      // It deleted only in Edit, and silently did nothing otherwise; now it asks, or says why it cannot.
      e.preventDefault()
      // Before: with Edit off it only said "Turn on Edit to delete steps". Starting to delete turns Edit on.
      if (!editing) editMode = true
      confirmDeleteSteps(node, view.selection)
    }
  }

  // One preview in flight at a time; the newest request waits its turn.
  let previewing = false
  let queued: (() => Promise<Slot>) | null = null
  async function preview(ask: () => Promise<Slot>) {
    if (previewing) {
      queued = ask
      return
    }
    previewing = true
    try {
      slot = (await ask()) as Slot
    } finally {
      previewing = false
    }
    if (queued) {
      const next = queued
      queued = null
      preview(next)
    }
  }

  const onDrag = (i: DragInfo) =>
    preview(() => FlowService.Preview(node, i.unit, i.step, i.lift, Math.round(i.x), Math.round(i.y), i.snap) as Promise<Slot>)

  async function onDrop(i: DragInfo) {
    slot = null
    queued = null
    await FlowService.Drop(node, i.unit, i.step, i.lift, Math.round(i.x), Math.round(i.y), i.snap, i.atX, i.atY)
  }

  // Done in the code view applies what was typed first; with problems, Edit stays on to fix them.
  async function toggleEdit() {
    if (editMode && mode === 'code' && !(await code!.settle())) return
    editMode = !editMode
  }

  async function show(next: 'canvas' | 'code') {
    if (next === mode) return
    // Typed code is applied first; with problems the user stays to fix them.
    if (mode === 'code' && !(await code!.settle())) return
    mode = next
  }

  // The popup that adds a step: opened by the + on either side of a card (near that card), the Add step button
  // and the / key (at the end, or after the selected step). It shows only in Edit.
  let popup = $state<{ x: number; y: number; near: { step: string; before: boolean } | null; on: { step: string; outcome: string } | null; into?: { step: string; lane: number } } | null>(null)
  function openPopup(x: number, y: number, near: { step: string; before: boolean } | null) {
    popup = { x, y, near, on: null }
  }
  // The + beside an outcome port: the step picked is added to run on that outcome of the step.
  function openPopupOn(step: string, outcome: string, x: number, y: number) {
    popup = { x, y, near: null, on: { step, outcome } }
  }
  // The Add a step button of a lane in the side panel: the step picked goes at the end of that lane of the selected step.
  function openPopupInto(lane: number, e: MouseEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    popup = { x: r.left, y: r.bottom, near: null, on: null, into: { step: view.selected, lane } }
  }
  // The + Add a step in an empty lane on the canvas: the step picked goes into that lane of its container.
  function openPopupInLane(container: string, lane: number, e: MouseEvent) {
    popup = { x: e.clientX, y: e.clientY, near: null, on: null, into: { step: container, lane } }
  }
  function openPopupAtButton(e: MouseEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    openPopup(r.left, r.bottom, null)
  }
  // A Route's case port label opened for editing: select the Route (the edit applies to the selected step), then show the test.
  let caseAt = $state<{ index: number; x: number; y: number } | null>(null)
  async function openCase(step: string, index: number, e: MouseEvent) {
    const at = { index, x: e.clientX, y: e.clientY }
    await FlowService.Select(node, step)
    caseAt = at
  }

  // A Start or End row opened for editing: the input or output behind it, and where it was clicked.
  let io = $state<{ role: 'start' | 'end'; index: number; x: number; y: number } | null>(null)
  // Moving a step or opening a row with Edit off did nothing but say "Turn on Edit"; now the gesture turns Edit on
  // (Edit stays a switch), and the toast, at most once in a while, says what changed.
  let lockedAt = 0
  function tellLocked() {
    if (embedded || mode !== 'canvas') return
    editMode = true
    if (Date.now() - lockedAt < 4000) return
    lockedAt = Date.now()
    ui.toast('Edit is on: you can change the flow now.')
  }
  function openIO(role: 'start' | 'end', key: string, e: MouseEvent) {
    if (!editing) tellLocked()
    const list = role === 'start' ? view.inputs : view.outputs
    const index = list.findIndex((i) => key === (role === 'start' ? 'input:' : 'output:') + i.name)
    if (index >= 0) io = { role, index, x: e.clientX, y: e.clientY }
  }
  // Where the editor of a new Start or End row opens: at the row itself, as when it is clicked, not in the middle
  // of the window. The row is drawn once the view has come back from Go, so wait for it a moment.
  async function whereIsRow(role: 'start' | 'end', name: string): Promise<{ index: number; x: number; y: number }> {
    const list = () => (role === 'start' ? view.inputs : view.outputs)
    for (let tries = 0; tries < 20 && !list().some((i) => i.name === name); tries++) await new Promise((r) => setTimeout(r, 25))
    await tick()
    const index = list().findIndex((i) => i.name === name)
    const row = document.querySelectorAll(`.edgecard.${role} .row:not(.add)`)[Math.max(index, 0)]
    const r = row?.getBoundingClientRect()
    return { index: index >= 0 ? index : list().length, x: r ? r.left + r.width / 2 : window.innerWidth / 3, y: r ? r.bottom : 140 }
  }
  async function addInput() {
    try {
      const name = await FlowService.AddInput(node, '')
      io = { role: 'start', ...(await whereIsRow('start', name)) }
    } catch (e) {
      ui.toast(errorText(e))
    }
  }
  async function addOutput() {
    try {
      const name = await FlowService.AddOutput(node, '')
      io = { role: 'end', ...(await whereIsRow('end', name)) }
    } catch (e) {
      ui.toast(errorText(e))
    }
  }

  // The selected card's toolbar: add opens the popup after the step; the rest act on it at once.
  function onTool(tool: 'add' | 'skip' | 'break' | 'duplicate' | 'delete', step: string, e: MouseEvent) {
    if (tool === 'add') openPopup(e.clientX, e.clientY, { step, before: false })
    else if (tool === 'skip') toggleSkip(step)
    else if (tool === 'break') toggleBreak(step)
    else if (tool === 'duplicate') FlowService.Duplicate(node, step)
    else confirmDeleteSteps(node, [step])
  }
  // A breakpoint is kept with the open flow, not in the file, so it is not an edit. A step that cannot have one (inside a
  // loop or a branch) is refused with the reason, which is shown.
  function toggleBreak(step: string) {
    FlowService.ToggleBreak(node, step).catch(ui.fail)
  }
  // When a session pauses, the canvas shows the step it waits before, whatever was looked at last.
  $effect(() => {
    const at = view.debug.paused
    if (at) untrack(() => showStep(at))
  })
  // A skip is saved with the flow, so it is an edit: it is offered only in Edit.
  function toggleSkip(step: string) {
    FlowService.ToggleSkip(node, step).catch(ui.fail)
  }
  // Right-click on a card: what the toolbar and the side panel offer for it, in one place. Opening the request works on a
  // flow that is not being edited, since it does not change the flow; the rest are edits.
  let runner = $state<ReturnType<typeof RunMenu> | undefined>()
  function stepMenu(step: string, e: MouseEvent) {
    const u = view.diagram.units.find((x) => x.nodes.includes(step))
    const type = u?.types[u.nodes.indexOf(step)]
    const calls = type === 'request' || type === 'subflow'
    const skipped = view.skips.steps.includes(step)
    const items: MenuItem[] = []
    if (calls) items.push({ label: type === 'request' ? 'Open request' : 'Open flow', run: () => void openStepTarget(node, step) })
    // Copying changes nothing, so it works without Edit. The steps are the selection when this one is in it.
    const copied = view.selection.includes(step) ? view.selection : [step]
    const what = copied.length === 1 ? 'the step' : 'the steps'
    items.push({ label: copied.length === 1 ? 'Copy' : `Copy ${copied.length} steps`, run: async () => void copy(await FlowService.CopySteps(node, copied), what) })
    items.push({ label: 'Copy as portable', run: async () => void copy(await FlowService.CopyStepsPortable(node, copied), `${what} as portable`) })
    // Pausing before a step changes nothing in the file, so it works without Edit.
    items.push({ label: 'Pause before this step', checked: view.debug.breaks.includes(step), run: () => toggleBreak(step) })
    // Running part of the flow reads the others' results from the last run, so it needs no Edit.
    if (runner && !view.run.running && !shown) {
      const go = (scope: 'only' | 'until' | 'from') => () => void runner?.runPart(step, scope)
      items.push({ label: '', separator: true, run: () => {} })
      items.push({ label: 'Run from here', run: go('from') })
      items.push({ label: 'Run until here', run: go('until') })
      items.push({ label: 'Run only this step', run: go('only') })
      items.push({ label: '', separator: true, run: () => {} })
    }
    if (editing) items.push({ label: 'Paste', run: () => void clipKey('paste') })
    if (editing && view.selection.includes(step) && view.selection.length > 1) items.push({ label: 'Group these steps (Ctrl+G)', run: () => void groupSelected() })
    if (editing && view.diagram.groups?.some((g) => g.steps.includes(step))) items.push({ label: 'Ungroup', run: () => FlowService.Ungroup(node, step).catch(ui.fail) })
    if (editing) items.push({ label: '', separator: true, run: () => {} })
    if (editing) {
      items.push({ label: SKIP_LABEL, checked: skipped, run: () => toggleSkip(step) })
      items.push({ label: '', separator: true, run: () => {} })
      items.push({ label: 'Add a step after', run: () => openPopup(e.clientX, e.clientY, { step, before: false }) })
      items.push({ label: 'Duplicate', run: () => void FlowService.Duplicate(node, step) })
      items.push({ label: 'Delete…', run: () => confirmDeleteSteps(node, view.selection.includes(step) && view.selection.length > 1 ? view.selection : [step]) })
    }
    if (items.length) ui.openMenu(e.clientX, e.clientY, items)
  }
  const onColour = (step: string, colour: string) => FlowService.SetColor(node, step, colour).catch(ui.fail)
  const onArrows = (step: string, style: string) => FlowService.SetArrowStyle(node, step, style).catch(ui.fail)
  const onNote = (step: string, text: string) => FlowService.SetNote(node, step, text).catch(ui.fail)
  // A group is a framed, foldable label on the canvas: nothing about the run changes. Folding is kept with the flow's layout.
  function onGroup(op: GroupOp, g: GroupBox, arg: string, e?: MouseEvent) {
    const first = g.steps[0]
    const last = g.steps[g.steps.length - 1]
    if (op === 'fold') void FlowService.Collapse(node, g.id, arg === 'on')
    else if (op === 'rename') FlowService.RenameGroup(node, first, arg).catch(ui.fail)
    else if (op === 'colour') FlowService.SetGroupColour(node, first, arg).catch(ui.fail)
    else if (op === 'note') FlowService.SetGroupNote(node, first, arg).catch(ui.fail)
    else if (op === 'ungroup') FlowService.Ungroup(node, first).catch(ui.fail)
    else if (op === 'add' && e) openPopup(e.clientX, e.clientY, { step: last, before: false })
    else if (op === 'skip') {
      // Skipping a group skips every step in it; when all are skipped already it takes the marks off.
      const marked = g.steps.filter((s) => view.skips.steps.includes(s))
      for (const s of marked.length === g.steps.length ? marked : g.steps.filter((s) => !marked.includes(s))) toggleSkip(s)
    } else if (op === 'delete') confirmDeleteSteps(node, g.steps)
  }
  // Group the selected steps (they must sit next to each other) in a framed box named by the person afterwards.
  async function groupSelected() {
    try {
      const id = await FlowService.Group(node, '')
      if (id) ui.toast('Grouped. Double-click the name to rename it.')
    } catch (err) {
      ui.fail(err)
    }
  }
  // The step a new one would follow, when it gives a status to route by: a request, a URL call or a webhook.
  const routeAfter = $derived.by(() => {
    if (!popup) return ''
    const after = popup.near ? (popup.near.before ? '' : popup.near.step) : view.selected
    const u = view.diagram.units.find((x) => x.nodes.includes(after))
    const type = u?.types[u.nodes.indexOf(after)]
    return type && ['request', 'fetch', 'webhook'].includes(type) ? after : ''
  })
  // The popup's list: the kinds, and after Route the shortcut that routes by the status of the step before.
  const popupSteps = $derived(
    withoutStrayLoopControl(withRouteByStatus(flowCatalogs.steps, routeAfter), view.diagram.units, {
      into: popup?.into?.step,
      at: popup?.near ? (popup.near.step) : popup?.on ? popup.on.step : view.selected,
    }),
  )
  function addPicked(s: StepChoice) {
    const near = popup?.near
    const on = popup?.on
    const into = popup?.into
    const after = routeAfter
    popup = null
    if (into) FlowService.AddStepInto(node, s.type, into.step, into.lane).catch(ui.fail)
    else if (on) FlowService.AddStepOnOutcome(node, s.type, on.step, on.outcome).catch(ui.fail)
    else if (s.mode === 'status' && after) FlowService.AddRouteByStatus(node, after).catch(ui.fail)
    else if (near) FlowService.AddStepNear(node, s.type, near.step, near.before)
    else if (s.type === 'set' && s.mode) FlowService.AddPresetStep(node, s.mode)
    else FlowService.AddStep(node, s.type, 0, 0, 0, false)
  }

  // What the canvas tells this editor. Without Edit the canvas offers no way to add, restyle or rewire.
  const actions: CanvasActions = $derived({
    onselect: selectOnCanvas,
    onconnect: (from, to) => FlowService.Connect(node, from, to).catch(ui.fail),
    wireTargets: editing ? (from, kind) => FlowService.WireTargets(node, from, kind) : undefined,
    onfail: (step) => FlowService.RouteFailure(node, step, '').catch(ui.fail),
    onoutcome: (from, outcome, to) => FlowService.ConnectOutcome(node, from, outcome, to).catch(ui.fail),
    onaddon: openPopupOn,
    onarrow: (from, to, outcomes) => FlowService.SetArrow(node, from, to, outcomes).catch(ui.fail),
    onlocked: tellLocked,
    oncollapse: (unit, on) => FlowService.Collapse(node, unit, on),
    onopen: (step) => openStepTarget(node, step),
    onaddcase: (id) => FlowService.AddCaseTo(node, id),
    onaddinlane: openPopupInLane,
    oncontext: stepMenu,
    onadd: editing ? openPopup : undefined,
    ontoolbar: editing ? onTool : undefined,
    oncolour: editing ? onColour : undefined,
    onarrows: editing ? onArrows : undefined,
    oncase: editing ? openCase : undefined,
    onnote: editing ? onNote : undefined,
    ongroup: editing ? onGroup : undefined,
    onedgerow: openIO,
    onmoveinput: editing ? (from, to) => FlowService.MoveInput(node, from, to).catch(ui.fail) : undefined,
    onaddinput: editing ? addInput : undefined,
    onaddoutput: editing ? addOutput : undefined,
    ondrag: onDrag,
    ondrop: onDrop,
    oncancel: () => (slot = null),
    onviewchange: (v) => (app.canvasViews[node] = v),
    ondata: editing ? onData : undefined,
  })
</script>

{#snippet outputDock(step: string, pinned: boolean, pin: () => void)}
  <OutputDock {view} {step} {pinned} onpin={pin} saved={shown} />
{/snippet}

{#snippet why()}
  {#if inspection}
    <RunExplainer {node} run={shown ?? LIVE} {inspection} baselineLabel={greenRow ? runTime(greenRow) : ''} baselineId={greenRow?.id ?? ''} onshow={showStep} onrerun={rerunFromPanel} onopen={(step) => void openStepTarget(node, step)} onclose={() => (explainHidden = explainedRun)} />
  {/if}
{/snippet}

{#snippet timingPanel()}
  <TimingChart bars={timing} onselect={showStep} />
{/snippet}

{#snippet pastPanel()}
  <PastRuns runs={historyRows} {shown} onpick={(id) => toggleShownRun(node, id)} />
{/snippet}

{#snippet rowPanel(row: string, close: () => void)}
  <RowEditor {view} {row} onclose={close} />
{/snippet}

<svelte:window {onkeydown} />

<div class="editor" bind:this={root}>
  <header>
    {#if app.find(node)?.status}<StatusIcon mark={app.find(node)!.status!} size="md" />{/if}
    <strong>{view.name}</strong>
    <!-- A failed run's chip and buttons take the room: the header must not wrap and move the canvas under the pointer. -->
    {#if !embedded && view.facts && !(editing && failedSteps.length)}<span class="facts">{view.facts}</span>{/if}
    {#if !embedded}<Chips {view} /><SkipChip {view} {editing} />{/if}
    {#if failedSteps.length && !view.run.running}
      <button class="failed" title="Show the step the run failed at" onclick={showFailure}><Icon name="close" size="xs" /> Failed at {failedSteps[0]}{failedSteps.length > 1 ? ` +${failedSteps.length - 1}` : ''}</button>
      {#if inspection?.verdict.tally && !explainerShown}<span class="tally">{inspection.verdict.tally}</span>{/if}
      {#if !embedded && !shown && !editing}<Button small onclick={() => emit('run')}>Run again</Button>{/if}
    {/if}
    {#if !embedded}
      <span class="views"><Segmented label="View" items={[{ id: 'canvas', label: 'Canvas' }, { id: 'code', label: 'Code' }]} value={mode} onpick={(id) => show(id as 'canvas' | 'code')} /></span>
    {/if}
    <span class="spacer"></span>
    {#if !embedded}
      <span class="live" role="status" aria-live="polite">{#if view.run.running}<span class="status"><Status tone="info" plain>Running…</Status></span>
      {:else if view.run.summary && !view.run.error}<span class={failedSteps.length ? 'sr-only' : 'status'}><Status tone={failedSteps.length ? 'bad' : 'ok'} plain>{view.run.summary}</Status></span>{/if}</span>
      <RunMenu bind:this={runner} {view} disabled={!!shown} />
      <FlowTools {view} />
    {/if}
    {#if editing}
      <Button title="Add a step (/)" onclick={openPopupAtButton}>+ Add step</Button>
      <IconButton icon="undo" size="md" disabled={!view.canUndo} label={withShortcut(view.undoLabel, 'Ctrl+Z', isMac())} onclick={() => FlowService.Undo(node)} />
      <IconButton icon="redo" size="md" disabled={!view.canRedo} label={withShortcut(view.redoLabel, 'Ctrl+Shift+Z', isMac())} onclick={() => FlowService.Redo(node)} />
    {/if}
    {#if !embedded}
      <Toggle framed checked={editMode} onchange={toggleEdit} title={editMode ? 'Editing: switch off for more room for the graph' : 'Switch on to add, move and link steps'}>Edit</Toggle>
    {/if}
    {#if !embedded}<Button variant={unsaved ? 'primary' : 'secondary'} disabled={!unsaved} onclick={() => app.save(node)}>Save</Button>{/if}
    {#if !embedded}<IconButton icon="more" label="More" onpointerdown={(e) => e.stopPropagation()} onclick={moreMenu} />{/if}
  </header>
  <DebugBar {view} />
  {#if !embedded && panels.steps === LIVE}<StepsPanel {view} onselect={showStep} />{/if}
  {#if !embedded && panels.steps && panels.steps !== LIVE && savedRuns[panels.steps]}<StepsPanel {view} run={savedRuns[panels.steps]} label={runLabel(panels.steps)} onselect={showStep} />{/if}
  {#if !embedded && panels.timeline === LIVE && canShowTimeline}<RunTimeline bars={view.run.timeline} onselect={showStep} />{/if}
  {#if !embedded && panels.timeline && panels.timeline !== LIVE && savedRuns[panels.timeline]}<RunTimeline bars={savedRuns[panels.timeline].timeline} label={runLabel(panels.timeline)} onselect={showStep} />{/if}
  {#if !embedded && shown}
    <!-- Before: a reopened flow had no colours or boxes, and a saved run could only be read as a list. -->
    <Banner tone="info" icon="◷">
      <strong>Showing {runLabel(shown) || 'a saved run'}.</strong> The cards and boxes are what that run did; nothing here runs.
      {#snippet actions()}
        <Button small onclick={() => backToLive(node)}>Back to live</Button>
      {/snippet}
    </Banner>
  {/if}
  <!-- A run's error gets its own line: in the header it was cut to a few words. On the canvas it lies over the top, so
       that nothing moves under the pointer. Before: it pushed the canvas and the side panel down mid-edit. -->
  {#snippet runFailed()}
    {#if !embedded && !shown && !explainerShown && view.run.error && !view.run.running && dismissedError !== view.run.error}
      <Banner tone="fail">
        <strong>Run failed.</strong> <Problem text={view.run.error ?? ""} />
        {#snippet actions()}
          {#if failedSteps.length}<Button small onclick={showFailure}>Show step</Button>{/if}
          {#if view.run.runId && !inspectorOpen(node, LIVE)}<Button small onclick={() => openRunPanel(node, 'inspector', LIVE)}>Inspect run</Button>{/if}
          <IconButton icon="close" size="xs" label="Dismiss" onclick={() => (dismissedError = view.run.error ?? "")} />
        {/snippet}
      </Banner>
    {/if}
  {/snippet}
  {#if mode === 'code'}
    {@render runFailed()}
    <div class="work"><div class="center"><CodeView bind:this={code} {view} editable={editing} /></div></div>
  {/if}
  <FileBanner dirty={view.dirty} onDisk={view.onDisk} needsDrop={view.needsDrop} revert={() => FlowService.Revert(node)} compare={() => FlowService.CompareDisk(node) as Promise<DiskDiff>} keep={() => FlowService.KeepMine(node)} saveDropping={() => FlowService.SaveDroppingComments(node)} declineDrop={() => FlowService.DeclineDrop(node)} />
  <div class="work" hidden={mode === 'code'}>
    <div class="center">
    <div class="canvas">
      <Canvas
        runs={app.trends[node]?.steps}
        bind:this={canvas}
        diagram={view.diagram}
        cards={dense(view.cards)}
        data={view.data}
        selection={view.selection}
        statuses={dense(statuses)}
        results={dense(results)}
        {through}
        differs={differing}
        {slot}
        editable={editing}
        start={view.start}
        end={view.end}
        initialView={app.canvasViews[node] ?? null}
        panel={editing ? rowPanel : undefined}
        dock={outputDock}
        {actions}
      />
      <!-- After the canvas, so it paints over it. -->
      {#if mode !== 'code'}<div class="runfail">{@render runFailed()}</div>{/if}
      {#if showWrapBar(editing, view.selection.length)}<WrapBar {node} count={view.selection.length} />{/if}
      {#if editing && view.diagram.units.length === 0}
        <div class="blank" role="note">
          <strong>This flow has no steps yet.</strong>
          <p>Start with one of these:</p>
          <div class="row">
            <Button variant="primary" onclick={openPopupAtButton}>Add a step</Button>
            <Button onclick={() => app.openScreen('screen:blueprints', 'Blueprints')}>From a blueprint</Button>
            <Button onclick={() => app.openScreen('screen:import', 'Import')}>Import</Button>
          </div>
          <p class="muted">Drag from a card's right-hand port to another card to run them in order.</p>
        </div>
      {/if}
    </div>
    <VarsBar vars={view.vars} onselect={showStep} />
    {#if !embedded}
      <FlowDock why={explainerShown ? why : undefined} timing={timelineRows(timing).length > 1 ? timingPanel : undefined} runs={historyRows.some((r) => r.counted !== false) ? pastPanel : undefined} />
    {/if}
    </div>
    <SidePanel {view} {editing} onaddinside={editing ? openPopupInto : undefined} />
  </div>
</div>

{#if wire}
  <WirePanel {node} from={wire.from} to={wire.to} x={wire.x} y={wire.y} choices={wire.choices} onclose={() => (wire = null)} />
{/if}

{#if caseAt}
  <CaseEditor {view} index={caseAt.index} x={caseAt.x} y={caseAt.y} onclose={() => (caseAt = null)} />
{/if}

{#if io}
  {@const item = (io.role === 'start' ? view.inputs : view.outputs)[io.index]}
  {#if item}<IOEditor {node} role={io.role} index={io.index} {item} x={io.x} y={io.y} onclose={() => (io = null)} />{/if}
{/if}

{#if popup}
  <StepPopup steps={popupSteps} x={popup.x} y={popup.y} onpick={addPicked} onclose={() => (popup = null)} />
{/if}

<style>
  .live { display: contents; }
  .facts { color: var(--muted); font-size: var(--fs-sm); white-space: nowrap; }
  .tally { color: var(--muted); font-size: var(--fs-sm); white-space: nowrap; }
  .failed { display: inline-flex; align-items: center; gap: var(--sp-1); border-radius: var(--r-pill); padding: 1px var(--sp-2-5); font: inherit; font-size: var(--fs-sm); background: transparent; border: 1px solid var(--fail); color: var(--fail-text); white-space: nowrap; }
  .editor { position: absolute; inset: 0; display: flex; flex-direction: column; }
  /* The bar wraps onto a second row in a narrow window (a big text size or a high zoom), so Run and Save stay reachable. */
  header {
    min-height: var(--head-h);
    flex: none;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--sp-1) var(--sp-2);
    padding: 0 var(--sp-3);
    border-bottom: 1px solid var(--line);
  }
  header strong { flex: 0 1 auto; min-width: 120px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  header :global(button) { white-space: nowrap; }
  .work { flex: 1; min-height: 0; display: flex; }
  .views { display: flex; margin-left: var(--sp-3); }
  .work[hidden] { display: none; }
  .runfail { position: absolute; inset: 0 0 auto; background: var(--panel); }
  .runfail:empty { display: none; }
  .center { flex: 1; min-width: 0; display: flex; flex-direction: column; position: relative; }
  /* The canvas keeps a height it can be read at; the run panel under it gives way first. */
  .canvas { flex: 1 1 200px; min-height: 200px; position: relative; overflow: hidden; }
  .blank { position: absolute; left: 50%; top: 50%; transform: translate(-50%, -50%); max-width: 420px; text-align: center; padding: var(--sp-4) var(--sp-6); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); display: flex; flex-direction: column; gap: var(--sp-2); }
  .blank p { margin: 0; color: var(--muted); font-size: var(--fs-sm); }
  .blank .row { display: flex; gap: var(--sp-2); justify-content: center; flex-wrap: wrap; }
  .status { color: var(--muted); font-size: var(--fs-sm); max-width: 360px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  button {
    background: transparent;
    color: var(--text);
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    padding: var(--sp-1) var(--sp-3);
    font: inherit;
  }
  button:hover:not(:disabled) { background: var(--raised-3); }
  button:disabled { opacity: var(--op-disabled); }
  /* the same strong blue as a request's Send, not the paler accent */
</style>
