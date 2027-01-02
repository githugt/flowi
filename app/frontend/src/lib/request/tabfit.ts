// Which request sections get a tab of their own when the row is too narrow for all of them; the rest are under More.

/** What a tab row keeps however narrow it gets: checking a response is what a send is often for. */
export const KEPT_TABS = ['Assert']

/**
 * The sections of `names` that fit in `room`, in their order, at least one. The ones in `keep` that the row has are
 * kept, and the others give way from the last one back.
 * Before: "Assertions" moved under More as soon as other tabs gained count badges.
 */
export function fitTabs(names: string[], room: number, widthOf: (name: string) => number, keep: string[]): string[] {
  const kept = names.filter((n) => keep.includes(n))
  let used = kept.reduce((sum, n) => sum + widthOf(n), 0)
  const others: string[] = []
  for (const name of names) {
    if (kept.includes(name)) continue
    used += widthOf(name)
    if (used > room) break
    others.push(name)
  }
  const out = names.filter((n) => kept.includes(n) || others.includes(n))
  return out.length ? out : names.slice(0, 1)
}
