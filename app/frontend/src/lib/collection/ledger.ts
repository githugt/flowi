// What the Ledger screen says about what flows left behind, and how a removal went. The counts and reasons come from
// Go; this only words them.
import type { LedgerClean } from '$lib/app/types'

const things = (n: number) => `${n} ${n === 1 ? 'thing' : 'things'}`

/** Why an entry is still here: its removal failed, it was kept on purpose, or it cannot be sent again. */
export type LedgerKind = 'failed' | 'kept' | 'stuck'

export const KINDS: Record<LedgerKind, { word: string; tone: string }> = {
  failed: { word: 'Removal failed', tone: 'var(--fail)' },
  kept: { word: 'Kept on purpose', tone: 'var(--c-amber)' },
  stuck: { word: 'Cannot remove', tone: 'var(--muted)' },
}

export const entryKind = (e: { state: string; removable: boolean }): LedgerKind => (!e.removable ? 'stuck' : e.state === 'failed' ? 'failed' : 'kept')

/** What an empty ledger offers to copy, to be pasted into a flow's steps. */
export const CLEAN_UP_STEP = `- id: undo_create
  type: cleanup
  request: orders/delete
  with:
    id: "{{nodes.create.body.id}}"
`

/** The removals of several runs as one result. */
export const cleanSum = (all: LedgerClean[]): LedgerClean => ({
  removed: all.reduce((n, r) => n + r.removed, 0),
  failed: all.reduce((n, r) => n + r.failed, 0),
  skipped: all.reduce((n, r) => n + r.skipped, 0),
  problems: all.flatMap((r) => r.problems ?? []),
  error: all.find((r) => r.error)?.error ?? '',
})

/** What the toast says after Remove: what went, what did not, and the first reason. */
export function cleanText(r: LedgerClean): { text: string; ok: boolean } {
  if (r.error) return { text: r.error, ok: false }
  const parts = [`Removed ${things(r.removed)}`]
  if (r.failed) parts.push(`${r.failed} failed`)
  if (r.skipped) parts.push(`${r.skipped} skipped`)
  const text = parts.join(', ') + (r.problems.length ? `. ${r.problems[0]}` : '.')
  return { text, ok: !r.failed && !r.skipped }
}

