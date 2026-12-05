// When the person was last in this workspace, kept per workspace in the browser's storage, so the Home page can say what
// happened since: runs, failures, schedules that fired. Go counts (WelcomeService.Since); this file only keeps the moment.
// A visit is the window being open: the moment is written every minute while it is, and when it is hidden or closed, so a
// crash still leaves a recent one. The moment read is the one the previous window left, read once, before this window
// writes its own over it.
// Before: the Home page said what was wrong now and nothing about the night: a quiet night and a night with the runner off
// looked the same.

const PREFIX = 'flowi.home.lastvisit:'

/** A gap shorter than this is not "away": a reload, or a short break, has nothing to report. */
export const AWAY_AFTER_MS = 10 * 60 * 1000

/** How often the moment is written while the window is open. */
export const BEAT_MS = 60 * 1000

/** The key of a workspace: where its workspace.yaml lives, else its name. */
export function workspaceKey(tree: { folder?: string; name?: string } | null | undefined): string {
  return tree?.folder || tree?.name || ''
}

function read(key: string): number | null {
  try {
    const raw = localStorage.getItem(PREFIX + key)
    const n = raw === null ? NaN : Number(raw)
    return Number.isFinite(n) && n > 0 ? n : null
  } catch {
    return null // storage can be blocked: there is then no earlier visit to report
  }
}

function write(key: string, at: number) {
  try {
    localStorage.setItem(PREFIX + key, String(Math.floor(at)))
  } catch {
    /* not kept: the next window has no earlier visit to report */
  }
}

const earlier = new Map<string, number | null>()

/** The moment the previous window of this workspace was last seen, null for the first visit or when it was not kept. */
export function previousVisit(key: string): number | null {
  if (!key) return null
  if (!earlier.has(key)) earlier.set(key, read(key))
  return earlier.get(key) ?? null
}

/** Whether the person was away long enough, at `now`, for a summary to be worth showing. */
export function wasAway(prev: number | null, now: number): prev is number {
  return prev !== null && now - prev >= AWAY_AFTER_MS
}

/**
 * Starts keeping the visit of a workspace: reads the previous moment first, then writes now, every minute, and when the page
 * is hidden or closed. Returns the function that stops. Called once the workspace is known.
 */
export function startVisitTracking(key: string, now: () => number = Date.now): () => void {
  if (!key) return () => {}
  previousVisit(key)
  const beat = () => write(key, now())
  beat()
  const timer = setInterval(beat, BEAT_MS)
  const hidden = () => {
    if (document.visibilityState === 'hidden') beat()
  }
  document.addEventListener('visibilitychange', hidden)
  window.addEventListener('pagehide', beat)
  return () => {
    clearInterval(timer)
    document.removeEventListener('visibilitychange', hidden)
    window.removeEventListener('pagehide', beat)
  }
}

/** Forgets what was read, for the tests: a real window reads once per page load. */
export function forgetEarlierVisits() {
  earlier.clear()
}
