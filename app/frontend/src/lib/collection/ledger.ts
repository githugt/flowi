// What the Ledger screen says about what flows left behind, and how a removal went. The counts and reasons come from
// Go; this only words them.
import type { LedgerClean, LedgerRun } from '$lib/app/types'

const things = (n: number) => `${n} ${n === 1 ? 'thing' : 'things'}`

/** The line under a run: how many things are left, and how many of them are removable. */
export function runSummary(run: LedgerRun): string {
  const left = run.entries.length
  const stuck = run.entries.filter((e) => !e.removable).length
  const base = `${things(left)} left`
  return stuck ? `${base}, ${stuck} ${stuck === 1 ? 'holds' : 'hold'} a secret and cannot be removed now` : base
}

/** What the toast says after Remove: what went, what did not, and the first reason. */
export function cleanText(r: LedgerClean): { text: string; ok: boolean } {
  if (r.error) return { text: r.error, ok: false }
  const parts = [`Removed ${things(r.removed)}`]
  if (r.failed) parts.push(`${r.failed} failed`)
  if (r.skipped) parts.push(`${r.skipped} skipped`)
  const text = parts.join(', ') + (r.problems.length ? `. ${r.problems[0]}` : '.')
  return { text, ok: !r.failed && !r.skipped }
}

/** The runs of every collection that have something left, newest first as Go sent them. */
export const totalLeft = (scopes: { runs: LedgerRun[] }[]): number => scopes.reduce((n, s) => n + s.runs.reduce((m, r) => m + r.entries.length, 0), 0)

/** Why an entry is in the ledger, in a word for the chip. */
export const stateWord = (state: string): string => (state === 'failed' ? 'removal failed' : 'kept')
