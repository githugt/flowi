// Which tab of the footer panel is open, kept apart from the footer so that anything can ask for a tab: the Runs tab and the
// flow's menu open the Run inspector, the response's chip opens Results, Find anything and the command list open either.
// Opening a tab that belongs to a kind of editor (the inspector to flows, Results to requests) also puts it away for that
// kind, so it is the tab found open when the editor is brought to the front, even when it is asked for before that.
import { kindOfTab, type FooterState, type FooterTab } from './footertabs'
import type { Section } from '$lib/response/resultlane'

export const footerDock = $state<FooterState>({ open: null, last: {} })

/** Opens a tab of the panel (the panel opens with it, and the tab is the one in front). */
export function openFooterTab(tab: FooterTab) {
  footerDock.open = tab
  const kind = kindOfTab(tab)
  if (kind) footerDock.last = { ...footerDock.last, [kind]: tab }
}

/** Shuts the panel; the tab it showed is still the one chosen for its kind. */
export function closeFooterPanel() {
  footerDock.open = null
}

/** Whether a tab is the open one. */
export function footerShows(tab: FooterTab): boolean {
  return footerDock.open === tab
}

/** What a tab's own button does: opens it, or shuts the panel when it is the one open. */
export function toggleFooterTab(tab: FooterTab) {
  if (footerDock.open === tab) closeFooterPanel()
  else openFooterTab(tab)
}

// The section of Results in front for each request when the panel is narrow (one column at a time), and which section was
// just written to, so the panel can bring it into view.
const sections = $state<Record<string, Section>>({})

/** The section of Results in front for a request. */
export function resultsSection(node: string): Section {
  return sections[node] ?? 'checks'
}

/** Puts a section of a request's Results in front. */
export function showResultsSection(node: string, section: Section) {
  sections[node] = section
}
