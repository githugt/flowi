// Send and see: whether the response's tree is drawn against the last good response (marks in the margin, "Only changes",
// the Compare with… menu, the ignored fields). It is a per-person choice kept in the browser's storage, and it starts
// off: the "n changes" chip beside the response's time stays either way, and turns the view on with one click.
// Before: the marks were always drawn, so a person who only wanted to read the response could not have a plain tree.
const KEY = 'flowi.sendSeeDiff'

/** Whether the stored text says the view is on; anything else, or nothing, is off. */
export function parseDiffView(raw: string | null | undefined): boolean {
  return raw === 'on'
}

function load(): boolean {
  try {
    return parseDiffView(localStorage.getItem(KEY))
  } catch {
    return false
  }
}

export const diffView = $state({ on: load() })

export function setDiffView(on: boolean) {
  diffView.on = on
  try {
    localStorage.setItem(KEY, on ? 'on' : 'off')
  } catch {
    // storage is blocked: the choice lasts until the window is closed
  }
}
