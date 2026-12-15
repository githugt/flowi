// Whether the body editor wraps long lines. On by default: a long JSON line used to run off the side of the box.
// Kept in the browser's storage (a per-person look, not part of any request), with the page working without it.
const KEY = 'flowi.bodyWrap'

function load(): boolean {
  try {
    return localStorage.getItem(KEY) !== 'off'
  } catch {
    return true
  }
}

export const bodyWrap = $state({ on: load() })

export function setBodyWrap(on: boolean) {
  bodyWrap.on = on
  try {
    localStorage.setItem(KEY, on ? 'on' : 'off')
  } catch {
    // storage is blocked: the choice lasts until the window is closed
  }
}
