// What the flow's failure panel says of a run: Go's inspection (FlowService.InspectRun) already names the failed steps and the
// first difference; this picks the parts and words the one sentence of the first panel.
import type { RunInspection } from './runinspect'
import type { DiffLine } from './runinspect'

export interface ExplainerParts {
  /** Every step that did not finish well, in the order the run took them. */
  failedSteps: string[]
  /** The first step that differs from the baseline, as a sentence; null with no baseline or nothing different. */
  first: { step: string; sentence: string; lines: DiffLine[] } | null
}

/** "In create, it got something else back." The text after the step's name is Go's. */
export function firstSentence(step: string, text: string): string {
  const said = text.trim().replace(/\.$/, '')
  return `In ${step}, ${said}.`
}

/** When a run started, short, for "Compared with the last passing run, 15:30": the clock to the minute, with the day when it is not today. */
export function runTime(row: { day: string; clock: string; label: string }): string {
  const clock = /^\d{1,2}:\d{2}/.exec(row.clock)?.[0] ?? ''
  if (!clock) return row.label
  return row.day && row.day.toLowerCase() !== 'today' ? `${row.day} ${clock}` : clock
}

/** The parts of the panel for an inspection; `hasBaseline` is whether the run was read against an earlier passing one. */
export function explainerParts(inspection: RunInspection, hasBaseline: boolean): ExplainerParts {
  const f = hasBaseline ? inspection.first : undefined
  return {
    failedSteps: [...inspection.verdict.failedSteps],
    first: f ? { step: f.step, sentence: firstSentence(f.step, f.text), lines: f.lines } : null,
  }
}
