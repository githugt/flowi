import { agoText } from '$lib/format/ago'
import { untilText } from '$lib/format/until'

export interface ScheduleRowLike {
  disabled: boolean
  flowLabel: string
  /** Set for a schedule that runs a notebook. */
  notebook?: string
  nextAt: string
}

export interface RowStatus {
  text: string
  /** true when the row has a real next run to show on the strip */
  firing: boolean
}

/** What a row says when the switch is off. Off is how the app opens, so this is a plain fact, not a warning. */
export const SCHEDULES_OFF_ROW = 'Schedules are off'

/** The line under the header while the switch is off: what is true, and what to do. */
export const SCHEDULES_OFF_NOTICE = 'Schedules are off: nothing will run. Turned on, they run while this window is open.'

/** The switch's label, which is also its accessible name: the state it is in, in the words of the screen. */
export function runnerLabel(state: string): string {
  return ({ starting: 'Starting…', stopping: 'Stopping…', running: 'Schedules on' } as Record<string, string>)[state] ?? 'Schedules off'
}

/**
 * What a schedule row says about its next run. Before, the row said "Next run in 3 h" although the runner was off or
 * no flow matched, and once the time had passed it read "Next run " with nothing after it.
 */
export function scheduleStatus(s: ScheduleRowLike, runnerOn: boolean, now: number): RowStatus {
  if (s.disabled) return { text: 'Disabled', firing: false }
  if (!s.flowLabel) return { text: `${s.notebook ? 'Notebook' : 'Flow'} not found: it will not run`, firing: false }
  if (!s.nextAt) return { text: 'Never fires', firing: false }
  if (!runnerOn) return { text: SCHEDULES_OFF_ROW, firing: false }
  const until = untilText(s.nextAt, now)
  return { text: until ? `Next run ${until}` : 'Due now', firing: true }
}

/** The result of a schedule's newest run, as a row says it. */
export interface ResultLike {
  status: string
  at: string
  took: string
  trigger: string
}

const WORDS: Record<string, string> = {
  passed: 'Passed',
  failed: 'Failed',
  error: 'Ended with an error',
  aborted: 'Did not finish',
  // A report with no ending: the run was cut off, or is still going (Go says which, by how old the report is).
  unfinished: 'Did not finish',
  running: 'Running',
  cancelled: 'Cancelled',
}

/** "Failed" or "Did not finish": how the run ended, with a word for each status Go can give. */
export function resultWord(status: string): string {
  return WORDS[status] ?? status
}

/** The rest of the line after the word: "9 hours ago · 6 m 12 s · by schedule nightly". */
export function resultRest(r: ResultLike, now: Date): string {
  return [agoText(r.at, now), r.took, r.trigger && `by ${r.trigger}`].filter(Boolean).join(' · ')
}

/** How many runs a schedule's strip holds. */
export const STRIP_LENGTH = 14

/** How a run is drawn on the strip: a bar in the pass or fail colour, a short one for a run that did not count either way. */
export type MarkLook = 'ok' | 'bad' | 'warn' | 'muted'

const LOOKS: Record<string, MarkLook> = { passed: 'ok', failed: 'bad', error: 'bad', aborted: 'bad', unfinished: 'bad', running: 'warn', cancelled: 'muted' }

/** The look of a status; an unknown one is muted rather than guessed. */
export function markLook(status: string): MarkLook {
  return LOOKS[status] ?? 'muted'
}

/** "Last 12 runs: 10 passed, 1 failed, 1 did not finish", for the strip's label; "No runs yet" when it is empty. */
export function stripSummary(marks: { status: string }[]): string {
  if (!marks.length) return 'No runs yet'
  const counts = new Map<string, number>()
  for (const m of marks) counts.set(resultWord(m.status).toLowerCase(), (counts.get(resultWord(m.status).toLowerCase()) ?? 0) + 1)
  const parts = [...counts].map(([word, n]) => `${n} ${word}`)
  return `Last ${marks.length} ${marks.length === 1 ? 'run' : 'runs'}: ${parts.join(', ')}`
}

/** The empty places to the left of the marks that keep the strip as wide as it is when it is full. */
export function stripPadding(marks: unknown[]): number[] {
  return Array.from({ length: Math.max(0, STRIP_LENGTH - marks.length) }, (_, i) => i)
}
