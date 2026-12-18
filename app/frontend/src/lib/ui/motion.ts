// Motion that CSS cannot do alone: what leaves has to stay in the page until it has gone, which takes a Svelte transition.
// The speeds and curves are the tokens of app.css (--t-*, --ease-*), read when the transition starts. Under
// prefers-reduced-motion app.css sets every --t-* to 0ms, so a transition here reads 0 and does not run: there is no
// second reduced-motion rule to keep in step.
import type { TransitionConfig } from 'svelte/transition'
import { isFailedStatus } from '$lib/flow/stepstatus'

/** A duration token of app.css in milliseconds ('--t-base' gives 180), 0 when it is zeroed or unknown. */
export function tokenMs(name: string, root: Element = document.documentElement): number {
  const raw = getComputedStyle(root).getPropertyValue(name).trim()
  const n = parseFloat(raw)
  if (!Number.isFinite(n)) return 0
  return raw.endsWith('ms') ? n : n * 1000
}

/** The easing of a cubic-bezier(x1, y1, x2, y2) as a function of the progress 0..1, solved the way CSS does. */
export function bezier(x1: number, y1: number, x2: number, y2: number): (t: number) => number {
  const at = (a: number, b: number, s: number) => 3 * a * (1 - s) * (1 - s) * s + 3 * b * (1 - s) * s * s + s * s * s
  return (x) => {
    if (x <= 0) return 0
    if (x >= 1) return 1
    // Find the curve's parameter for this x by bisection: it is monotonic for the curves in app.css.
    let lo = 0
    let hi = 1
    for (let i = 0; i < 24; i++) {
      const mid = (lo + hi) / 2
      if (at(x1, x2, mid) < x) lo = mid
      else hi = mid
    }
    return at(y1, y2, (lo + hi) / 2)
  }
}

/** An easing token of app.css ('--ease-inout') as a function; linear when the token is not a cubic-bezier. */
export function tokenEase(name: string, root: Element = document.documentElement): (t: number) => number {
  const raw = getComputedStyle(root).getPropertyValue(name)
  const m = /cubic-bezier\(\s*(-?[\d.]+)\s*,\s*(-?[\d.]+)\s*,\s*(-?[\d.]+)\s*,\s*(-?[\d.]+)\s*\)/.exec(raw)
  return m ? bezier(Number(m[1]), Number(m[2]), Number(m[3]), Number(m[4])) : (t) => t
}

/**
 * A tab opening or closing: it grows from nothing to its width while it fades in, and goes the same way. Its
 * neighbours slide to fill the room, which is the only thing that moves. `quiet` skips it (the tabs of a restored
 * session are not opened one by one). A closing tab is inert while it leaves, so a click cannot land on it.
 */
export function room(node: HTMLElement, params: { quiet?: boolean } = {}, options: { direction?: 'in' | 'out' | 'both' } = {}): TransitionConfig {
  const width = node.offsetWidth
  const duration = params.quiet ? 0 : tokenMs('--t-base')
  if (options.direction === 'out') node.inert = true
  // The title must not re-flow (and ellipsise) as the width changes: App.svelte keeps it at its full size meanwhile.
  // A leaving tab is removed when it is done; an arriving one is let go at the end of its intro.
  if (duration > 0) {
    node.dataset.moving = ''
    node.addEventListener('introend', () => delete node.dataset.moving, { once: true })
  }
  return {
    duration,
    easing: tokenEase('--ease-inout'),
    css: (t) => `overflow: hidden; max-width: ${width * t}px; opacity: ${t};`,
  }
}

/**
 * A row of a list arriving or going (a saved run, a schedule, a toast): the space it takes opens or closes while it
 * fades, so the rows around it slide to their place instead of jumping. It is the same easing as a tab, over the base
 * duration. `gap` is the gap of the list the row stands in, which a leaving row takes with it so nothing steps at the
 * end; `slide` is how far it travels sideways as it goes. `quiet` skips it. A leaving row is inert, so a click cannot
 * land on it. Under reduced motion the duration is 0 and the row simply appears or goes.
 */
export function row(node: HTMLElement, params: { quiet?: boolean; gap?: number; slide?: number } = {}, options: { direction?: 'in' | 'out' | 'both' } = {}): TransitionConfig {
  const height = node.offsetHeight
  const gap = params.gap ?? 0
  const slide = params.slide ?? 0
  // Padding and borders close with the height: a box cannot be shorter than them, so the row would stop short and jump.
  const cs = getComputedStyle(node)
  const [pt, pb, bt, bb] = [cs.paddingTop, cs.paddingBottom, cs.borderTopWidth, cs.borderBottomWidth].map((v) => parseFloat(v) || 0)
  const content = cs.boxSizing === 'border-box' ? height : Math.max(0, height - pt - pb - bt - bb)
  if (options.direction === 'out') node.inert = true
  const duration = params.quiet ? 0 : tokenMs('--t-base')
  return {
    duration,
    easing: tokenEase('--ease-inout'),
    // No css at 0 ms (quiet, or reduced motion): the row simply comes or goes, with no animation made for it.
    css: duration
      ? (t, u) =>
          `overflow: hidden; height: ${content * t}px; padding-top: ${pt * t}px; padding-bottom: ${pb * t}px; border-top-width: ${bt * t}px; border-bottom-width: ${bb * t}px; opacity: ${t};` +
          (gap ? ` margin-bottom: ${-gap * u}px;` : '') +
          (slide ? ` transform: translateX(${slide * u}px);` : '')
      : undefined,
  }
}

/**
 * The sidebar unfolding: it slides in from the left edge of the window to its place over the slow duration, and the work beside it
 * is pushed along by the room it takes, so nothing jumps at the end. Its own width does not change, so its contents are not re-laid
 * out on the way. Only the opening moves: folding it away is at once, as the rail takes its place. Under reduced motion the duration is 0.
 * Before: it was there in one frame.
 */
export function drawer(node: HTMLElement, params: { quiet?: boolean } = {}): TransitionConfig {
  const width = node.offsetWidth
  const duration = params.quiet ? 0 : tokenMs('--t-slow')
  return {
    duration,
    easing: tokenEase('--ease-out'),
    css: duration ? (_t, u) => `margin-left: ${-width * u}px;` : undefined,
  }
}

/**
 * A panel under the work (the footer's, whichever tab opens it: Activity, the run inspector, results) opening: it slides up from
 * under the pane over the slow duration, the whole of its height, as the mockup's dock does; its contents fade in a beat later
 * (the run inspector's and the results' own animation), so it never shows half laid out. Only the opening moves; it goes at once when it is closed. It plays when the panel is opened while
 * the screen is there, not when a screen is built with the panel already open (a tab you come back to).
 * Before: it rose 10 px over the base duration while it faded, so a tall panel seemed to appear in place.
 */
export function dock(_node: HTMLElement, params: { quiet?: boolean } = {}): TransitionConfig {
  return {
    duration: params.quiet ? 0 : tokenMs('--t-slow'),
    easing: tokenEase('--ease-out'),
    css: (_t, u) => `transform: translateY(${u * 100}%);`,
  }
}

/**
 * A drawer that floats over the foot of a pane (the result lane was one, before it moved to the footer): it comes up from behind its strip over the slow duration, the
 * whole of its height, with the part below the strip clipped so it never shows outside its pane, and goes back the same way over
 * the fast one. The clip leaves 40 px round the box for its shadow. `quiet` skips it. A leaving drawer is inert.
 * Before: it faded in and rose 4 px, and went at once.
 */
export function sheet(node: HTMLElement, params: { quiet?: boolean } = {}, options: { direction?: 'in' | 'out' | 'both' } = {}): TransitionConfig {
  const leaving = options.direction === 'out'
  if (leaving) node.inert = true
  const duration = params.quiet ? 0 : tokenMs(leaving ? '--t-fast' : '--t-slow')
  return {
    duration,
    easing: tokenEase(leaving ? '--ease-in' : '--ease-out'),
    css: duration ? (_t, u) => `transform: translateY(${u * 100}%); clip-path: inset(-40px -40px calc(${u * 100}% - ${(1 - u) * 40}px) -40px);` : undefined,
  }
}

/**
 * A dialog leaving: the box fades and shrinks a little (`pop`) and the dim layer behind it just fades (`veil`), over the fast
 * duration, quicker than the opening (Modal's CSS: the layer fades in and the box rises 5 px from 98%). The leaving dialog is
 * inert, so a click cannot land on it. They are global transitions because a dialog is taken out by the screen that holds it,
 * not by a block of its own. Under reduced motion the duration is 0 and the dialog simply goes.
 * Before: a dialog and its layer vanished in one frame.
 */
export function pop(node: HTMLElement): TransitionConfig {
  node.inert = true
  const duration = tokenMs('--t-fast')
  // No css at 0 ms: the dialog is taken out at once, with no animation made for it (and none to cancel in a test's fake DOM).
  return { duration, easing: tokenEase('--ease-in'), css: duration ? (t, u) => `opacity: ${t}; transform: translateY(${u * 5}px) scale(${1 - u * 0.02});` : undefined }
}
export function veil(node: HTMLElement): TransitionConfig {
  node.inert = true
  const duration = tokenMs('--t-fast')
  return { duration, easing: tokenEase('--ease-in'), css: duration ? (t) => `opacity: ${t};` : undefined }
}

/**
 * A group of a tree closing: its rows roll up and fade over the fast duration, the opening's mirror and quicker, and the
 * rows below slide up with it instead of jumping. The caller passes `quiet` for a group too long to lay out on every
 * frame, and for one that closes because a search ended. It is a height in pixels measured when it starts, so it needs
 * nothing of the rows inside it (and a group opened again while it was closing simply runs back).
 */
export function fold(node: HTMLElement, params: { quiet?: boolean } = {}): TransitionConfig {
  const height = node.offsetHeight
  return {
    duration: params.quiet ? 0 : tokenMs('--t-fast'),
    easing: tokenEase('--ease-inout'),
    css: (t) => `overflow: hidden; height: ${height * t}px; opacity: ${t};`,
  }
}

/** The tone of a status word for the wash of a change: green for a pass, red for a failure, the accent for the rest. */
export function statusTone(status: string): 'ok' | 'bad' | '' {
  if (['passed', 'ok', 'success', 'succeeded', 'done'].includes(status)) return 'ok'
  if (isFailedStatus(status) || status === 'fail' || status === 'bad') return 'bad'
  return ''
}

/**
 * A Svelte action for a row whose status changes (a step going from running to passed or failed): when `status`
 * changes, not when the row is first drawn, it sets `data-changed` to the tone and restarts the wash and the ring of
 * app.css (the row tints and fades back over --t-wash; a `.pingmark` inside it sends out one ring). Under reduced
 * motion the tokens are 0 and nothing is seen. It never delays or blocks anything: it only marks the row.
 */
export function changed(node: HTMLElement, status: string) {
  let last = status
  return {
    update(next: string) {
      if (next === last) return
      last = next
      delete node.dataset.changed
      void node.offsetWidth // restart the animation when it changes twice in a row
      node.dataset.changed = statusTone(next)
    },
  }
}

/** The mount of a row that arrives while the list is on screen gets the one accent wash (`.arrived`); `quiet` is the list read when its screen opened. */
export function arrived(node: HTMLElement, params: { quiet?: boolean } = {}) {
  if (!params.quiet) node.classList.add('arrived')
}
