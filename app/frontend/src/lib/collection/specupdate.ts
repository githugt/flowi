import { plural } from '$lib/format/plural'
import { listKeyTarget } from '$lib/keys/listkeys'
import type { SpecChangeItem, SpecReach, SpecReview } from '$lib/app/types'

// What the update and check dialogs show of a review. Go works out the changes, their order, what they reach and the
// lines of "If you update" (app/internal/bridge/spec_review.go); this only narrows the list to a chip and picks a row.

export type ReviewFilter = 'all' | 'breaking' | 'safe' | 'info'

/** The chips above the list, each with how many changes it shows. */
export function filterItems(r: SpecReview): { id: ReviewFilter; label: string }[] {
  const total = r.breaking + r.safe + r.info
  return [
    { id: 'all', label: `All ${total}` },
    { id: 'breaking', label: `Breaking ${r.breaking}` },
    { id: 'safe', label: `Safe ${r.safe}` },
    { id: 'info', label: `Info ${r.info}` },
  ]
}

/** One row of the list: the change, where it is in the review, and whether a heading for its operation goes above it. */
export interface ReviewRow {
  index: number
  change: SpecChangeItem
  heading: boolean
}

/** The changes a chip shows, in the review's order; the first of each operation carries its heading. */
export function visibleRows(r: SpecReview, filter: ReviewFilter): ReviewRow[] {
  const rows: ReviewRow[] = []
  r.changes.forEach((change, index) => {
    if (filter !== 'all' && change.severity !== filter) return
    rows.push({ index, change, heading: rows.length === 0 || rows[rows.length - 1].change.operation !== change.operation })
  })
  return rows
}

/** The rows cut into one list per operation, each starting at a heading. */
export function groupRows(rows: ReviewRow[]): ReviewRow[][] {
  const groups: ReviewRow[][] = []
  for (const r of rows) {
    if (r.heading) groups.push([])
    groups[groups.length - 1].push(r)
  }
  return groups
}

/** The change an arrow key moves to from `current` (an index into the review), or null for any other key. Home and End go to the ends. */
export function moveChange(rows: ReviewRow[], current: number, key: string): number | null {
  if (!rows.length) return null
  const at = rows.findIndex((x) => x.index === current)
  if (key === 'Home') return rows[0].index
  if (key === 'End') return rows[rows.length - 1].index
  const to = listKeyTarget(key, at, rows.length)
  return to === null ? null : rows[to].index
}

/** The change that is shown: the one picked if the chip still shows it, else the first the chip shows. */
export function shownChange(rows: ReviewRow[], picked: number): ReviewRow | undefined {
  return rows.find((x) => x.index === picked) ?? rows[0]
}

/** The words next to the tick box that says the breaking changes were read. */
export function ackLabel(breaking: number): string {
  return `I have read the ${plural(breaking, 'breaking change')}`
}

/** Whether Update can be pressed: a breaking update needs the tick first. */
export function canUpdate(r: SpecReview, ticked: boolean, busy: boolean): boolean {
  return !busy && (r.breaking === 0 || ticked)
}

/** How a severity is worded and which Status tone draws it. */
export function severityOf(severity: string): { word: string; tone: 'bad' | 'ok' | 'info' } {
  if (severity === 'breaking') return { word: 'Breaking', tone: 'bad' }
  if (severity === 'safe') return { word: 'Safe', tone: 'ok' }
  return { word: 'Info', tone: 'info' }
}

/** Whether what a change reaches is known: "sure", or "might" when a value is a {{template}} that only a run knows. */
export function chanceOf(reach: SpecReach): { word: string; tone: 'ok' | 'warn' } {
  return reach.certain ? { word: 'sure', tone: 'ok' } : { word: 'might', tone: 'warn' }
}

/** The pill a reached place wears: the change's method for a request, FLOW or HOOK for the others. */
export function reachVerb(reach: SpecReach, change: SpecChangeItem): string {
  if (reach.kind === 'flow') return 'FLOW'
  if (reach.kind === 'hook') return 'HOOK'
  return change.method || 'GET'
}

/** The heading over what the shown change reaches. */
export function reachHeading(change: SpecChangeItem): string {
  return change.reach.length ? `This change reaches ${plural(change.reach.length, 'place')}` : 'This change reaches nothing of yours'
}
