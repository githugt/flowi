/** A row with a key that is the same from one render to the next, so a list that grows or loses rows keeps the rest. */
export interface KeyedRow<T> {
  row: T
  key: string
}

/**
 * Keys each row by what `base` says of it; a row that says the same as an earlier one gets a count added, so keys are
 * always unique (a keyed each throws on a repeat). Before: the footer's log and problem lists had no key, so one new
 * line rebuilt the DOM of every row after it.
 */
export function keyRows<T>(rows: readonly T[], base: (row: T) => string): KeyedRow<T>[] {
  const seen = new Map<string, number>()
  return rows.map((row) => {
    const b = base(row)
    const n = seen.get(b) ?? 0
    seen.set(b, n + 1)
    return { row, key: n === 0 ? b : `${b}#${n}` }
  })
}
