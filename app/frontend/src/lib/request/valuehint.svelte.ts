// The one-time hint under a response: "Point at a value and press + check / extract". It shows until a value has been
// picked once (by that button or a click), then never again. Kept in the browser's storage, a per-person look and not
// part of any request; the page works without it.
// Before: the hint "Click a value to check or extract it." stayed under every response for good, and the actions
// themselves showed only after a click, so nothing on a value said it could be checked.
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
