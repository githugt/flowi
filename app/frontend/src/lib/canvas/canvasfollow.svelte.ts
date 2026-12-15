// Keeping the flow canvas oriented: it moves to a step that was just added, pasted or duplicated, and can follow a run as
// it goes. Following is a per-person choice, on by default, kept in the browser's storage.
// Before: the canvas stayed where it was, so a new step landed off screen and a run went on out of sight.
const KEY = 'flowi.followRun'

function load(): boolean {
  try {
    return localStorage.getItem(KEY) !== 'off'
  } catch {
    return true
  }
}

export const followRun = $state({ on: load() })

export function setFollowRun(on: boolean) {
  followRun.on = on
  try {
    localStorage.setItem(KEY, on ? 'on' : 'off')
  } catch {
    // storage is blocked: the choice lasts until the window is closed
  }
}

/** The step a run is at: the last one that is running, in the order the run listed them; '' when none is. */
export function runningStep(statuses: Record<string, string | undefined>): string {
  let at = ''
  for (const [id, s] of Object.entries(statuses)) if (s === 'running') at = id
  return at
}

/** The steps in `now` that were not in `before`, in order. `before` null means the first look: nothing is new. */
export function addedSteps(before: ReadonlySet<string> | null, now: string[]): string[] {
  return before === null ? [] : now.filter((id) => !before.has(id))
}
