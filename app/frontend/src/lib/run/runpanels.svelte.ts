// Which run the Steps list, the Timeline and the run inspector of an open flow show. The Steps list and the Timeline sit under the
// flow's toolbar; the inspector is a tab of the footer panel. They are opened from two places: the Runs tab, for any saved run,
// and the toolbar's More menu, for the run that just finished. The tab and the editor are different components, so what is open
// is kept here, by node.
// Before: both were toolbar buttons that could only show the last run, and the inspector slid up under the canvas.
import { closeFooterPanel, footerShows, openFooterTab } from '$lib/footer/footerdock.svelte'

/** The run that was just made in this window, as opposed to a saved one picked in the Runs tab. */
export const LIVE = 'live'

export type RunPanel = 'steps' | 'timeline' | 'inspector'

export interface RunPanels {
  /** The run each panel shows: LIVE, a saved run's id, or null while the panel is closed. */
  steps: string | null
  timeline: string | null
  /** The run the inspector in the footer reads against the last green one; null until one is chosen (it then reads the latest). */
  inspector: string | null
}

const state = $state<Record<string, RunPanels>>({})

/** What a node has open. */
export function runPanelsOf(node: string): RunPanels {
  return state[node] ?? { steps: null, timeline: null, inspector: null }
}

/** Opens a panel on a run, or closes it when it already shows that run. The inspector is in the footer: see toggleInspector. */
export function toggleRunPanel(node: string, panel: RunPanel, run: string) {
  if (panel === 'inspector') return toggleInspector(node, run)
  const now = runPanelsOf(node)
  state[node] = { ...now, [panel]: now[panel] === run ? null : run }
}

/** Opens a panel on a run, replacing the run it showed; unlike toggleRunPanel it never closes one that is open. */
export function openRunPanel(node: string, panel: RunPanel, run: string) {
  state[node] = { ...runPanelsOf(node), [panel]: run }
  // A panel that is asked for is a panel that is seen: the run inspector is a tab of the footer, which opens on it.
  if (panel === 'inspector') openFooterTab('inspector')
}

/** Whether the run inspector shows this run now: the footer is open on it, and it is the run chosen for the flow (the latest, until one is). */
export function inspectorOpen(node: string, run: string): boolean {
  return (runPanelsOf(node).inspector ?? LIVE) === run && footerShows('inspector')
}

/**
 * The inspector's visible button: opens it on a run; when the footer already shows it on that run, the panel shuts, so the
 * same button always does the next obvious thing. The run stays chosen for the flow.
 * Before: it opened a drawer under the canvas, which could be folded to a strip or closed.
 */
export function toggleInspector(node: string, run: string) {
  if (inspectorOpen(node, run)) closeFooterPanel()
  else openRunPanel(node, 'inspector', run)
}

// What the inspector of a flow was set to read with: the run it is compared with, the steps listed and the tab of the step.
// Kept by flow, so coming back to a flow finds the inspector as it was left (the footer builds it again for each tab).
export interface DockPrefs {
  compare: 'green' | 'previous' | 'off'
  filter: 'all' | 'failed' | 'changed'
  tab: 'io' | 'variables' | 'checks' | 'outcome'
}
const prefs = $state<Record<string, Partial<DockPrefs>>>({})

/** What a flow's inspector was set to, with the defaults for what was never set. */
export function dockPrefsOf(node: string): DockPrefs {
  return { compare: 'green', filter: 'all', tab: 'io', ...prefs[node] }
}

/** Keeps a choice made in a flow's inspector. */
export function setDockPrefs(node: string, patch: Partial<DockPrefs>) {
  prefs[node] = { ...prefs[node], ...patch }
}

// The run drawn on the canvas in place of the live one: the cards take its colours and the boxes under them its
// results. Null is the live state.
const shown = $state<Record<string, string | null>>({})

/** The saved run the canvas of a node shows, null while it shows the live state. */
export function shownRunOf(node: string): string | null {
  return shown[node] ?? null
}

/** Shows a saved run on the canvas, or goes back to the live state when it is the one shown already. */
export function toggleShownRun(node: string, run: string) {
  shown[node] = shown[node] === run ? null : run
}

/** Back to the live state. */
export function backToLive(node: string) {
  shown[node] = null
}

/** Closes a panel. */
export function closeRunPanel(node: string, panel: RunPanel) {
  state[node] = { ...runPanelsOf(node), [panel]: null }
}
