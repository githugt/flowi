// What the Home page keeps of the items the person waved away. Apart from lib/home/needsyou (which opens runs in the window) so
// the window's start-up can read it without a cycle.
// An item the person waved away stays away until something new happens: its id holds the run it is about, so a schedule
// that fails again comes back, and the one failure that was dismissed does not.
const dismissedKey = 'flowi.home.needs.dismissed'

/** The ids dismissed so far; none when storage is blocked or holds something else (the items then all show). */
export function readDismissedNeeds(): Set<string> {
  try {
    const got: unknown = JSON.parse(localStorage.getItem(dismissedKey) ?? '[]')
    return new Set(Array.isArray(got) ? got.filter((x): x is string => typeof x === 'string') : [])
  } catch {
    return new Set()
  }
}

/** Keeps the dismissed ids; a failed write only means the items are back next time. */
export function keepDismissedNeeds(ids: Set<string>) {
  try {
    if (ids.size) localStorage.setItem(dismissedKey, JSON.stringify([...ids]))
    else localStorage.removeItem(dismissedKey)
  } catch {
    /* not kept; they return at the next visit */
  }
}
