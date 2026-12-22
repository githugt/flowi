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

/**
 * Calls `step` with 0 to 1, eased, once per frame over `ms`: for what CSS cannot move (where the flow canvas looks, the
 * places of its cards). With no time (animations off) or no frames to draw on, it goes straight to 1. Returns a stop.
 */
export function tween(ms: number, ease: (t: number) => number, step: (e: number) => void): () => void {
  if (!ms || typeof requestAnimationFrame !== 'function') {
    step(1)
    return () => {}
  }
  let start: number | undefined
  step(0)
  let id = requestAnimationFrame(function frame(now) {
    start ??= now
    const t = Math.min(1, (now - start) / ms)
    step(t < 1 ? ease(t) : 1)
    if (t < 1) id = requestAnimationFrame(frame)
  })
  return () => cancelAnimationFrame(id)
}

/** How long a token runs for this element: 0 when motion is off, or where nothing can animate (a test's fake DOM). */
function playable(node: Element, token: string): number {
  return typeof node.animate === 'function' ? tokenMs(token) : 0
}

/** The sidebar folding away: it slides off the left edge over the work, which has its room at once (nothing is laid out again on the way). */
export function tuck(node: HTMLElement): TransitionConfig {
  const width = node.offsetWidth
  node.inert = true
  const duration = tokenMs('--t-slow')
  return {
    duration,
    easing: tokenEase('--ease-inout'),
    css: duration ? (_t, u) => `position: absolute; left: 0; top: 0; bottom: 0; z-index: var(--z-handle); transform: translateX(${-width * u}px);` : undefined,
  }
}

/**
 * A row taken out of a list by its own button: its room closes, then `done` removes it. It is for lists keyed by place,
 * where Svelte would take the last node away and not this one. With motion off `done` runs at once.
 */
export function leaveThen(node: HTMLElement | null | undefined, done: () => void): void {
  const ms = node ? playable(node, '--t-base') : 0
  if (!node || !ms) return done()
  // One at a time: the rows after it move up, and a second press would name the wrong one.
  if (node.parentElement?.querySelector(':scope > [data-leaving]')) return
  // Not inert: focus would leave the form, which then takes its rows from the saved ones again.
  node.dataset.leaving = ''
  node.style.pointerEvents = 'none'
  node.style.overflow = 'hidden'
  const gap = node.parentElement ? parseFloat(getComputedStyle(node.parentElement).rowGap) || 0 : 0
  const gone = node.animate(
    [
      { height: `${node.offsetHeight}px`, opacity: 1, marginBottom: '0px' },
      { height: '0px', opacity: 0, marginBottom: `${-gap}px`, paddingTop: '0px', paddingBottom: '0px', borderTopWidth: '0px', borderBottomWidth: '0px' },
    ],
    { duration: ms, easing: 'ease-in-out', fill: 'forwards' },
  )
  gone.onfinish = () => {
    done()
    // The node may stay and show the next row: let go of it once the list has been drawn again.
    queueMicrotask(() => {
      gone.cancel()
      node.style.overflow = ''
      node.style.pointerEvents = ''
      delete node.dataset.leaving
    })
  }
}

/** Slides an element to where it now is from where it was, given as offsets in its parent. */
function slideFrom(node: HTMLElement, left: number, top: number, ms: number): void {
  const dx = left - node.offsetLeft
  const dy = top - node.offsetTop
  if (dx || dy) node.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], { duration: ms, easing: 'ease-in-out' })
}

/**
 * On the parent of a keyed list: when its children change order (a tab or a step dropped elsewhere), they slide to their
 * new places. A child that only arrives or goes does not count: its own transition makes the room.
 */
export function reorders(node: HTMLElement) {
  if (typeof MutationObserver === 'undefined') return
  const places = () => new Map([...node.children].map((c, i) => [c as HTMLElement, { i, left: (c as HTMLElement).offsetLeft, top: (c as HTMLElement).offsetTop }]))
  let before = places()
  const remember = () => (before = places())
  const watch = new MutationObserver(() => {
    const now = places()
    const kept = [...now.keys()].filter((c) => before.has(c))
    const moved = kept.some((c, n) => n > 0 && before.get(c)!.i < before.get(kept[n - 1])!.i)
    const ms = moved ? playable(node, '--t-base') : 0
    if (ms) for (const c of kept) slideFrom(c, before.get(c)!.left, before.get(c)!.top, ms)
    before = now
  })
  watch.observe(node, { childList: true })
  // The places are read again just before the person moves something: a scroll or a resize may have shifted them.
  node.addEventListener('pointerdown', remember, true)
  node.addEventListener('keydown', remember, true)
  return {
    destroy() {
      watch.disconnect()
      node.removeEventListener('pointerdown', remember, true)
      node.removeEventListener('keydown', remember, true)
    },
  }
}

/**
 * The same for a list keyed by place, where the nodes stay and their contents move: call it before the row at `from` is
 * moved to `to`, and it slides each affected row in from the place its contents had.
 */
export function slideRows(rows: HTMLElement[], from: number, to: number, redrawn: Promise<unknown>): void {
  const ms = rows[0] ? playable(rows[0], '--t-base') : 0
  if (!ms || from === to) return
  const was = rows.map((r) => ({ left: r.offsetLeft, top: r.offsetTop }))
  const order = rows.map((_, i) => i)
  order.splice(to, 0, ...order.splice(from, 1))
  void redrawn.then(() => order.forEach((old, i) => slideFrom(rows[i], was[old].left, was[old].top, ms)))
}

/**
 * On a tab list: the underline of the tab in front slides from the tab it was under. A line of its own travels and the
 * tab's own border waits for it, so nothing about the tabs' layout changes. Tabs drawn as pills have no line to slide.
 */
export function underline(node: HTMLElement, active: unknown) {
  let last = active
  let line: HTMLElement | undefined
  const front = () => node.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]')
  let from = front()
  return {
    update(next: unknown) {
      if (next === last) return
      last = next
      line?.remove()
      const to = front()
      const old = from
      from = to
      const ms = to ? playable(to, '--t-base') : 0
      if (!ms || !to || !old?.isConnected || to === old || parseFloat(getComputedStyle(to).borderBottomWidth) === 0) return
      const at = (t: HTMLElement) => ({ left: `${t.offsetLeft}px`, top: `${t.offsetTop + t.offsetHeight - 2}px`, width: `${t.offsetWidth}px` })
      const drawn = document.createElement('span')
      drawn.setAttribute('aria-hidden', 'true')
      // The tabs' own colour transition is held off while the line travels. Before: the colour was read as the new tab's
      // border began to fade in, so the line was transparent and the underline seemed to jump.
      const still = [old, to]
      for (const t of still) t.style.transition = 'none'
      drawn.style.cssText = `position: absolute; height: 2px; pointer-events: none; background: ${getComputedStyle(to).borderBottomColor};`
      node.append(drawn)
      line = drawn
      to.style.borderBottomColor = 'transparent'
      const done = () => {
        drawn.remove()
        to.style.borderBottomColor = ''
        void to.offsetWidth // the border is back before the transition is
        for (const t of still) t.style.transition = ''
      }
      const slide = drawn.animate([at(old), at(to)], { duration: ms, easing: 'ease-in-out', fill: 'forwards' })
      slide.onfinish = done
      slide.oncancel = done
    },
    destroy() {
      line?.remove()
    },
  }
}

/**
 * On a <details>: it unfolds and folds over its height. The press on its summary is taken (the keyboard's too, which
 * arrives as a click); closing stays open until the height has gone. With motion off the browser does it as before.
 */
export function folding(node: HTMLDetailsElement) {
  let running: Animation | undefined
  let closing = false
  const click = (e: MouseEvent) => {
    const summary = (e.target as Element).closest('summary')
    if (!summary || summary.parentElement !== node || e.defaultPrevented) return
    const open = !node.open || closing
    const ms = playable(node, open ? '--t-slow' : '--t-fast')
    if (!ms) return
    e.preventDefault()
    const from = node.offsetHeight
    running?.cancel()
    node.open = open
    const to = node.offsetHeight
    node.open = true // the contents stay drawn while the height moves
    closing = !open
    node.style.overflow = 'hidden'
    running = node.animate([{ height: `${from}px` }, { height: `${to}px` }], { duration: ms, easing: 'ease-in-out' })
    running.onfinish = () => {
      node.open = open
      node.style.overflow = ''
      closing = false
    }
  }
  node.addEventListener('click', click)
  return { destroy: () => node.removeEventListener('click', click) }
}

/**
 * On a list of peekable rows (`[data-row]`): the lit length of its rail is told to move to the row under the pointer or
 * holding the focus, and to rest on the open one (`[data-open]`) otherwise. It only writes --lit-top, --lit-h and --lit-on;
 * the list's CSS draws the line and slides it over --t-base, so with motion off it is simply there.
 */
export function litrail(node: HTMLElement) {
  let near: HTMLElement | null = null
  const rowOf = (t: EventTarget | null) => (t instanceof Element ? t.closest<HTMLElement>('[data-row]') : null)
  const place = () => {
    const row = near?.isConnected ? near : node.querySelector<HTMLElement>('[data-row][data-open]')
    node.style.setProperty('--lit-on', row ? '1' : '0')
    if (!row) return
    const box = row.getBoundingClientRect()
    node.style.setProperty('--lit-top', `${box.top - node.getBoundingClientRect().top + node.scrollTop}px`)
    node.style.setProperty('--lit-h', `${box.height}px`)
  }
  const to = (e: Event) => {
    const row = rowOf(e.target)
    if (row === near) return
    near = row
    place()
  }
  const away = () => {
    near = null
    place()
  }
  node.addEventListener('pointerover', to)
  node.addEventListener('pointerleave', away)
  node.addEventListener('focusin', to)
  node.addEventListener('focusout', away)
  const rows = typeof MutationObserver === 'undefined' ? undefined : new MutationObserver(place)
  rows?.observe(node, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-open'] })
  // A row opening grows over a few frames: the line grows with it.
  const size = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(place)
  size?.observe(node)
  place()
  return {
    destroy() {
      rows?.disconnect()
      size?.disconnect()
      node.removeEventListener('pointerover', to)
      node.removeEventListener('pointerleave', away)
      node.removeEventListener('focusin', to)
      node.removeEventListener('focusout', away)
    },
  }
}

/** How long the pointer rests on a row before it opens to be read. */
export const DWELL_MS = 180

/**
 * Calls `on` once a mouse has rested on the node for DWELL_MS. It waits for the pointer to move, so a row that slides
 * under a still pointer, because one above it closed, does not open by itself.
 */
export function dwell(node: HTMLElement, on: () => void) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let then = on
  const stop = () => {
    clearTimeout(timer)
    timer = undefined
  }
  const move = (e: PointerEvent) => {
    if (e.pointerType !== 'mouse' || timer !== undefined) return
    timer = setTimeout(() => then(), DWELL_MS)
  }
  node.addEventListener('pointermove', move)
  node.addEventListener('pointerleave', stop)
  return {
    update(next: () => void) {
      then = next
    },
    destroy() {
      stop()
      node.removeEventListener('pointermove', move)
      node.removeEventListener('pointerleave', stop)
    },
  }
}
