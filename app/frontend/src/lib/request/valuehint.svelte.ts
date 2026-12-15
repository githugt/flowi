// The one-time hint under a response: "Click a value to check it or take it into a variable". It shows until a value
// has been picked once, then never again. Kept in the browser's storage, a per-person look and not
// part of any request; the page works without it.
// Before: the hint "Click a value to check or extract it." stayed under every response for good, and the actions
// themselves showed only after a click, so nothing on a value said it could be checked. A hover button "+ check /
// extract" then said so on every value, but it only picked the row, as a click on the row does, so it is gone.
const KEY = 'flowi.hint.pickValue'

function load(): boolean {
  try {
    return localStorage.getItem(KEY) === 'seen'
  } catch {
    return false
  }
}

export const valueHint = $state({ seen: load() })

/** The person has picked a value: the hint has done its job. */
export function markValueHintSeen() {
  if (valueHint.seen) return
  valueHint.seen = true
  try {
    localStorage.setItem(KEY, 'seen')
  } catch {
    // storage is blocked: the hint stays away until the window is closed
  }
}
