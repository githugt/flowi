// Which sections of a request the editor offers, and which of them go last under More.
// Before: every request showed sixteen sections. Outcomes is a flow concept (the arrows a step can leave by), yet it
// stood beside Params and Headers on a request no flow used, and Variables, Settings, Hooks, Schema and Cookies, which
// most requests never touch, were as prominent as Body.

/**
 * The sections few requests need: they are the last entries under More, below a rule, and they take a tab of the row only
 * when they are the section that is open. Trace is one: it needs a tracing backend most people have not set up. Fuzz is another: it sends bad bodies, which is for testing a server, not for building a request.
 * Before: Trace, being third from last of the usual order, took a tab of its own as soon as the row was wide enough.
 */
export const ADVANCED_SECTIONS = ['Trace', 'Variables', 'Settings', 'Hooks', 'Schema', 'Fuzz', 'Cookies']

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
