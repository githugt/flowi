// The tabs of the footer panel, and which of them the tab in front has. Details, Run log, Problems, Response history and
// Activity are the window's; the Run inspector belongs to a flow and Results to a request, and are there only while such a
// tab is in front. The panel remembers which tab it had open for each kind of editor, so going back to a flow brings back
// the inspector and going back to a request brings back its results. When the bar is too narrow the tabs that do not fit
// go into a menu, and the tab in front never does.
// Before: the run inspector was a drawer over the canvas of a flow and the result lane a drawer over the response of a request,
// each with a way of opening and closing of its own, and neither was in the footer where Activity and Problems are.

export type FooterTab = 'details' | 'log' | 'problems' | 'history' | 'activity' | 'inspector' | 'results'

/** What the tab in front is: a flow, a request, or anything else (a screen, an environment, the hooks). */
export type EditorKind = 'flow' | 'request' | 'other'

export const EVERYWHERE: readonly FooterTab[] = ['details', 'log', 'problems', 'history', 'activity']

/** The words on a tab, and what hovering it says. */
export const TAB_LABEL: Record<FooterTab, string> = {
  details: 'Details',
  log: 'Run log',
  problems: 'Problems',
  history: 'Response history',
  activity: 'Activity',
  inspector: 'Run inspector',
  results: 'Results',
}

// The colour of each tab's line, from the icon colours of app.css (--ic-*), the loader's spectrum, so the strip is told apart by more than grey
// words. The five that are always there run across it in the loader's order; the two that belong to an editor take a hue of their own.
// Red is left out: it means fail (the Problems count turns red when there are errors).
const TAB_HUE: Record<FooterTab, string> = {
  details: 'sky',
  log: 'green',
  problems: 'pink',
  history: 'amber',
  activity: 'purple',
  inspector: 'blue',
  results: 'teal',
}

/** The colour of a footer tab as a CSS value (`var(--ic-teal)`). */
export function footerTabTone(tab: FooterTab): string {
  return `var(--ic-${TAB_HUE[tab]})`
}

export const TAB_TIP: Record<FooterTab, string> = {
  details: 'The details of what is open',
  log: 'Sent requests and runs, line by line',
  problems: 'What opening the files found, and what sends reported',
  history: 'The responses of this session',
  activity: 'What is running now, and what just finished',
  inspector: 'What the last run did, step by step, read against the last run that passed',
  results: 'What the checks, extractions and outcomes do with the response on screen',
}

/** The kind of editor a window tab holds (`Tab.kind` of lib/app). */
export function editorKind(tabKind: string): EditorKind {
  return tabKind === 'flow' ? 'flow' : tabKind === 'request' ? 'request' : 'other'
}

/** The kind of editor a tab belongs to, or null for one every editor has. */
export function kindOfTab(tab: FooterTab): EditorKind | null {
  return tab === 'inspector' ? 'flow' : tab === 'results' ? 'request' : null
}

/** The tabs of the panel while a tab of this kind is in front, left to right. */
export function tabsFor(kind: EditorKind): FooterTab[] {
  return kind === 'flow' ? [...EVERYWHERE, 'inspector'] : kind === 'request' ? [...EVERYWHERE, 'results'] : [...EVERYWHERE]
}

/** The tab to draw open: the one asked for when this kind of editor has it, else none (the panel is shut). */
export function visibleTab(open: FooterTab | null, kind: EditorKind): FooterTab | null {
  return open && tabsFor(kind).includes(open) ? open : null
}

export interface FooterState {
  /** The tab open; null when the panel is shut. */
  open: FooterTab | null
  /** The tab that was open when each kind of editor was last in front (null: the panel was shut). */
  last: Partial<Record<EditorKind, FooterTab | null>>
}

/**
 * The state after the tab in front changes from one kind of editor to another: what was open is remembered for the kind
 * that is left, and the kind that is entered gets back what it had open (or the tab open now, when it has it too).
 */
export function switchKind(s: FooterState, from: EditorKind, to: EditorKind): FooterState {
  if (from === to) return s
  const leaving = visibleTab(s.open, from)
  // A tab that was asked for while another kind was in front (the Runs tab of a flow, opened from a request) was put away
  // for its own kind already: it is not what the kind that is left had open.
  const last = { ...s.last, [from]: leaving ?? (s.open === null ? null : s.last[from] ?? null) }
  if (to in last) return { open: visibleTab(last[to] ?? null, to), last }
  return { open: visibleTab(s.open, to), last }
}

/** A rough width of a tab in px, so the bar can tell how many fit before the menu: its label, its padding and its mark. */
export function tabWidth(label: string, marked: boolean, icon = false): number {
  if (icon) return 34 + (marked ? 22 : 0)
  return 18 + Math.ceil(label.length * 6.6) + (marked ? 26 : 0)
}

/** Room the "More" button takes at the end of the tabs. */
export const MORE_WIDTH = 64

/**
 * Which tabs are drawn and which go in the menu, in `room` px. The tab in front and the ones in `keep` (the kind's own tab) are
 * always drawn; the others go from the right until the rest fit. The order is the tabs' own.
 */
export function fitTabs(ids: readonly string[], widths: Record<string, number>, room: number, keep: readonly string[]): { shown: string[]; hidden: string[] } {
  const total = (list: string[]) => list.reduce((n, id) => n + (widths[id] ?? 0), 0)
  let shown = [...ids]
  if (total(shown) <= room) return { shown, hidden: [] }
  const budget = room - MORE_WIDTH
  while (total(shown) > budget) {
    const drop = [...shown].reverse().find((id) => !keep.includes(id))
    if (!drop) break
    shown = shown.filter((id) => id !== drop)
  }
  return { shown, hidden: ids.filter((id) => !shown.includes(id)) }
}

/** The mark on the Run inspector's tab: a run going on, a run that went wrong, or one that passed; none before any run. */
export function inspectorMark(run: { running: boolean; runId?: string; statuses: Record<string, string | undefined>; failed: boolean } | undefined): 'run' | 'fail' | 'ok' | '' {
  if (!run) return ''
  if (run.running) return 'run'
  const states = Object.values(run.statuses ?? {})
  if (run.failed) return 'fail'
  return run.runId && states.length ? 'ok' : ''
}
