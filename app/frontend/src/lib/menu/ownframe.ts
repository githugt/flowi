// Whether the page draws the window's buttons itself: Linux and Windows open the window with no title bar and say so in the
// address it loads (app/frame.go). macOS keeps its own buttons over the sidebar's corner, and a browser has none to draw.
export const drawsOwnFrame = (search: string = typeof location === 'undefined' ? '' : location.search): boolean => new URLSearchParams(search).get('frame') === 'own'

/** Whether the window behind the page is clear, so the page draws the window's corners (round) itself: Linux only, app/frame.go. */
export const roundsItself = (search: string = typeof location === 'undefined' ? '' : location.search): boolean => drawsOwnFrame(search) && new URLSearchParams(search).get('round') === '1'

/** Says on the page what the window is, so the styles can follow: the corners are the page's to round, and not when the window fills the screen. */
export function markFrame(root: HTMLElement = document.documentElement, search?: string): void {
  if (drawsOwnFrame(search)) root.dataset.frame = 'own'
  if (roundsItself(search)) root.dataset.round = ''
}
