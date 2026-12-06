// The box under a selected step on the canvas (what the step took in and gave out in the last run), and when it goes.
// Letting go of it is its own thing and has nothing to do with the selection: a click on the empty canvas, or Esc, only
// closes the box. The step stays selected, so the highlighted card, the run inspector and the side panel keep showing
// that step. Picking a step (the same one again, or another) opens the box again; a pinned box is never closed this way.
// Before: a click on the empty canvas cleared the selection, so the box, the inspector and the side panel all lost the step,
// and so did a drag of the canvas, which starts with the same press.

/** A press that moved less than this many screen points is a click, not a drag of the canvas. */
export const CLICK_SLOP = 4

/** Whether a press that went from (sx, sy) to (x, y) was a click: it did not travel as far as a drag takes. */
export function wasClick(sx: number, sy: number, x: number, y: number, slop = CLICK_SLOP): boolean {
  return Math.hypot(x - sx, y - sy) < slop
}

/** The key of a selection: what a dismissal is remembered against, so another selection is a new one. */
export const selectionKey = (selection: readonly string[]): string => selection.join('\u0000')

/** Whether the box of a step shows: a pinned one always, a selected one until its selection was let go of. */
export function boxShown(selected: boolean, pinned: boolean, dismissedKey: string, nowKey: string): boolean {
  if (pinned) return true
  return selected && !(dismissedKey !== '' && dismissedKey === nowKey)
}

/** What a click on the empty canvas (or Esc) remembers: the selection whose box was let go of ("" when nothing is selected). */
export function dismissedFor(selection: readonly string[]): string {
  return selectionKey(selection)
}
