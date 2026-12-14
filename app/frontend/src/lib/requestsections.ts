// Which sections of a request the editor offers, and which of them sit behind "Advanced".
// Before: every request showed sixteen sections. Outcomes is a flow concept (the arrows a step can leave by), yet it
// stood beside Params and Headers on a request no flow used, and Variables, Settings, Hooks, Schema and Cookies, which
// most requests never touch, were as prominent as Body.

/** The sections few requests need: behind the Advanced disclosure, not among the tabs or under More. */
export const ADVANCED_SECTIONS = ['Variables', 'Settings', 'Hooks', 'Schema', 'Cookies']

export const isAdvancedSection = (s: string): boolean => ADVANCED_SECTIONS.includes(s)

export interface SectionFacts {
  /** A flow has a step that calls this request. */
  usedInFlow: boolean
  /** The request already has outcome rules. */
  hasOutcomes: boolean
  /** Outcomes is the section open now (a shortcut, the pick bar's "Outcome…"): it stays. */
  outcomesOpen?: boolean
}

/** The sections to offer: Outcomes only where it means something. Every other section is kept. */
export function offeredSections(all: string[], f: SectionFacts): string[] {
  const outcomes = f.usedInFlow || f.hasOutcomes || !!f.outcomesOpen
  return outcomes ? all : all.filter((s) => s !== 'Outcomes')
}

/** Whether the Advanced strip shows: the person opened it, or the open section is one of its own. */
export function advancedShown(open: boolean, sections: string[], current: string): boolean {
  const own = sections.filter(isAdvancedSection)
  return own.length > 0 && (open || own.includes(current))
}
