// Where a sidebar section's rows are against the pinned headings, for the click on its heading.

export interface Span {
  top: number
  bottom: number
}

export interface Pinned {
  /** The scrolling list. */
  list: Span
  /** The section's place among the sections, and how many there are. */
  index: number
  total: number
  /** The height of one heading. */
  head: number
}

/**
 * Whether the person can see the section's rows: at least a row of them (or all of a shorter section) shows between the
 * headings pinned above and below.
 */
export function rowsInView(rows: Span, { list, index, total, head }: Pinned): boolean {
  const top = list.top + (index + 1) * head
  const bottom = list.bottom - (total - 1 - index) * head
  const seen = Math.min(rows.bottom, bottom) - Math.max(rows.top, top)
  return seen >= Math.min(head, rows.bottom - rows.top)
}

/** How far to scroll the list so the section's first row sits right under its pinned heading. */
export function scrollByToRows(rows: Span, { list, index, head }: Pinned): number {
  return rows.top - (list.top + (index + 1) * head)
}
