// Whether the Advanced sections of a request are open. Kept in the browser's storage, so the choice lasts from one
// request to the next and from one session to the next; it is a per-person look, not part of any request.
const KEY = 'flowi.advancedSections'

function load(): boolean {
  try {
    return localStorage.getItem(KEY) === 'open'
  } catch {
    return false
  }
}

export const advancedSections = $state({ open: load() })

export function setAdvancedSections(open: boolean) {
  advancedSections.open = open
  try {
    localStorage.setItem(KEY, open ? 'open' : 'closed')
  } catch {
    // storage is blocked: the choice lasts until the window is closed
  }
}
