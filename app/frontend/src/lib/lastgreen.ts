/** Statuses that count as a run that went wrong. */
const BAD = ['failed', 'error', 'aborted']

/**
 * The run to compare the newest one with: the newest run that passed, when the newest itself went wrong. Runs are
 * newest first. -1 when there is nothing to compare (no runs, the newest passed or was only cancelled, or no run ever
 * passed). Before: "what changed since it last worked" meant picking two runs by hand.
 *
 * `counted` says, run by run, whether it is a run of the flow itself (the Go side's RunSummary.Counted). A part of the
 * flow that passed is not green: it holds the outputs of the steps it ran and nothing else. Before: re-running from a
 * step and passing made that part run the "last green run" the next failure was compared with.
 */
export function lastGreenIndex(statuses: readonly string[], counted: readonly (boolean | undefined)[] = []): number {
  if (!statuses.length || !BAD.includes(statuses[0])) return -1
  return statuses.findIndex((s, i) => i > 0 && s === 'passed' && counted[i] !== false)
}

/** A saved run as the history lists it. */
export interface HistoryEntry {
  status: string
  counted?: boolean
}

/**
 * The run to compare run `at` of a history (newest first) with: the last green run before it, as an index into the
 * history; -1 when `at` did not go wrong or nothing before it passed. It is lastGreenIndex for any run, not only the
 * newest, so a saved run opened in the run inspector is read against what passed before it.
 */
export function baselineIndex(history: readonly HistoryEntry[], at: number): number {
  if (at < 0 || at >= history.length) return -1
  const rest = history.slice(at)
  const found = lastGreenIndex(rest.map((r) => r.status), rest.map((r) => r.counted))
  return found < 0 ? -1 : found + at
}

/**
 * The run to compare run `at` of a history (newest first) with as "the previous run": the next older run of the flow
 * itself, passed or not; -1 when there is none. A run of a part of the flow is skipped, since it holds only the steps it
 * ran and every other step would read as missing. Before: the only baseline was the last green run, so "what changed
 * since the run just before this one?" could not be asked.
 */
export function previousIndex(history: readonly HistoryEntry[], at: number): number {
  if (at < 0 || at >= history.length) return -1
  return history.findIndex((r, i) => i > at && r.counted !== false)
}
