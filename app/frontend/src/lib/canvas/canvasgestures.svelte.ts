// The pointer and wheel gestures of the flow canvas: pan, zoom, drag a card, lift a step out of a strip and draw a link.
// The Viewport owns where the canvas is looking; Gestures owns what a press in progress is doing. Neither knows the
// cards: the component says which unit was pressed, and the Go side hears of a drop once, on release.
import type { Attachment } from 'svelte/attachments'
import { debounced } from '$lib/app/debounce'
import { tokenEase, tokenMs, tween } from '$lib/ui/motion'
import { wheelReader } from './wheel'
import { wasClick } from './stepbox'
import { blockedUnits, type WireKind } from './wiretargets'
import { outcomeOfPort } from './arrows'
import { coreOf, isBlock } from './canvasnav'
import type { CanvasActions, CanvasView, DragInfo } from './canvasactions'
import type { Diagram, Unit } from '$lib/app/types'

export const MIN_K = 0.15
export const MAX_K = 3
export const SNAP_PX = 24 // screen points
export const DRAG_THRESHOLD = 4 // screen points before a press becomes a drag

/** Where the canvas is looking: pan, zoom, and the size of its window. Every change goes through set(), so the parent hears of it. */
export class Viewport {
  #view = $state<CanvasView>({ x: 40, y: 60, k: 1 })
  /** The size of the canvas element, kept up to date by the attachment. */
  size = $state({ w: 800, h: 500 })
  /**
   * True while the view pans or zooms, and for a moment after: the cards drop their shadows (a filter the browser
   * repaints per frame, per card) and get them back once the view is still.
   */
  moving = $state(false)
  readonly #still = debounced(() => (this.moving = false), 160)
  readonly #svg: () => SVGSVGElement
  readonly #changed: () => ((v: CanvasView) => void) | undefined
  // A mouse wheel zooms and Ctrl+wheel pans. Trackpad pinch arrives as a wheel event with ctrlKey set (Chromium,
  // WebView2) and zooms; two-finger scroll is a plain wheel event and pans. See lib/canvas/wheel.ts.
  readonly #readWheel = wheelReader()
  #gestureStart = 1
  #goal: CanvasView | null = null
  #stopGlide = () => {}

  constructor(svg: () => SVGSVGElement, initial: CanvasView | null, changed: () => ((v: CanvasView) => void) | undefined) {
    this.#svg = svg
    this.#changed = changed
    if (initial) this.#view = { ...initial }
  }

  get view(): CanvasView {
    return this.#view
  }

  /** Where the view is heading: the end of a glide in progress, else where it is. */
  get goal(): CanvasView {
    return this.#goal ?? this.#view
  }

  /** Stops a glide where it has got to (a press on the canvas, or any move by hand). */
  stop() {
    this.#stopGlide()
    this.#goal = null
  }

  /**
   * Takes the view to `to` over the slow duration, so the eye can follow a jump (Fit, a step found, a group zoomed to).
   * Moves made by hand use set(), which is instant and ends any glide.
   */
  glide(to: CanvasView) {
    this.stop()
    const from = this.#view
    const ms = typeof document === 'undefined' ? 0 : tokenMs('--t-slow')
    if (!ms) return this.#apply(to)
    this.#goal = to
    const mix = (a: number, b: number, e: number) => a + (b - a) * e
    this.#stopGlide = tween(ms, tokenEase('--ease-inout'), (e) => {
      if (e >= 1) this.#goal = null
      this.#apply(e >= 1 ? to : { x: mix(from.x, to.x, e), y: mix(from.y, to.y, e), k: mix(from.k, to.k, e) })
    })
  }

  set(v: CanvasView) {
    this.stop()
    this.#apply(v)
  }

  #apply(v: CanvasView) {
    this.#view = v
    this.moving = true
    this.#still()
    this.#changed()?.({ x: v.x, y: v.y, k: v.k })
  }

  panBy(dx: number, dy: number) {
    this.set({ ...this.#view, x: this.#view.x + dx, y: this.#view.y + dy })
  }

  zoomAt(cx: number, cy: number, factor: number) {
    const v = this.#view
    const k = Math.min(MAX_K, Math.max(MIN_K, v.k * factor))
    const f = k / v.k
    this.set({ k, x: cx - (cx - v.x) * f, y: cy - (cy - v.y) * f })
  }

  /** Zooms about the middle of the canvas (the − and + buttons). */
  zoomCentre(factor: number) {
    const s = this.#svg()
    this.zoomAt(s.clientWidth / 2, s.clientHeight / 2, factor)
  }

  /** Puts the canvas point (cx, cy) in the middle of the window, at the zoom it has. */
  centreOn(cx: number, cy: number) {
    const v = this.#view
    this.set({ ...v, x: this.size.w / 2 - cx * v.k, y: this.size.h / 2 - cy * v.k })
  }

  local(e: { clientX: number; clientY: number }) {
    const r = this.#svg().getBoundingClientRect()
    return { x: e.clientX - r.left, y: e.clientY - r.top }
  }

  /** Canvas coordinates of a client point, or null when it is outside the canvas. */
  toCanvas(clientX: number, clientY: number): { x: number; y: number; snap: number } | null {
    const r = this.#svg().getBoundingClientRect()
    if (clientX < r.left || clientX > r.right || clientY < r.top || clientY > r.bottom) return null
    const v = this.#view
    return { x: (clientX - r.left - v.x) / v.k, y: (clientY - r.top - v.y) / v.k, snap: SNAP_PX / v.k }
  }

  onwheel = (e: WheelEvent) => {
    e.preventDefault()
    const act = this.#readWheel(e)
    if (act.kind === 'zoom') {
      const p = this.local(e)
      this.zoomAt(p.x, p.y, act.factor)
    } else {
      this.panBy(-act.dx, -act.dy)
    }
  }

  // The last height the canvas had while it was shown; 0 before it was measured.
  #tall = 0

  /**
   * The canvas is now w by h. A change of height keeps what was in the middle in the middle: the run panel under the
   * canvas opening took the lower half away, and the steps with it. A hidden canvas (0 high) changes nothing.
   */
  resized(w: number, h: number) {
    this.size = { w, h }
    if (!h) return
    const by = this.#tall ? (h - this.#tall) / 2 : 0
    this.#tall = h
    if (!by) return
    const to = { ...this.goal, y: this.goal.y + by }
    if (this.#goal) this.glide(to)
    else this.set(to)
  }

  /** Put on the canvas svg: WebKit (macOS WKWebView) sends gesture events for pinch, and the element's size is watched. */
  attach: Attachment<SVGSVGElement> = (node) => {
    const start = (e: Event) => {
      e.preventDefault()
      this.#gestureStart = this.#view.k
    }
    // WebKit's GestureEvent is a UIEvent with a pointer position and a scale; TypeScript's DOM types do not know it.
    const change = (e: Event) => {
      e.preventDefault()
      if (!isGesture(e)) return
      const p = this.local(e)
      this.zoomAt(p.x, p.y, (this.#gestureStart * e.scale) / this.#view.k)
    }
    node.addEventListener('gesturestart', start)
    node.addEventListener('gesturechange', change)
    const ro = new ResizeObserver(() => this.resized(node.clientWidth, node.clientHeight))
    ro.observe(node)
    return () => {
      node.removeEventListener('gesturestart', start)
      node.removeEventListener('gesturechange', change)
      ro.disconnect()
    }
  }
}

interface Press {
  kind: 'pan' | 'unit'
  sx: number
  sy: number
  vx: number
  vy: number
  unit?: Unit
  step?: string
  lift?: boolean
  dragging: boolean
  locked?: boolean // Edit is off: dragging pans, and says so once
  told?: boolean
  background?: boolean // the press began on the empty canvas: if it ends where it began, it is a click on it
}

/** A needs link being drawn from a unit's port to the pointer; a value wire (data) is drawn the same way. */
export interface Link {
  from: string
  x: number
  y: number
  data?: boolean
  port?: string
  ports?: string[]
}

export interface GestureDeps {
  svg: () => SVGSVGElement
  vp: Viewport
  actions: () => CanvasActions
  editable: () => boolean
  diagram: () => Diagram
  byId: () => Map<string, Unit>
  /** The innermost unit at a canvas point. */
  unitAt: (x: number, y: number) => Unit | undefined
  /** A press on the empty canvas ended where it began. */
  backgroundClicked: () => void
}

export class Gestures {
  /** The unit being moved (not a lifted card) and how far. */
  moving = $state<{ id: string; dx: number; dy: number } | null>(null)
  /** A lifted card follows the pointer as a ghost. */
  ghost = $state<{ step: string; x: number; y: number } | null>(null)
  #link = $state<Link | null>(null)
  /** The units the link being drawn would be refused on, with why: asked of Go when the link starts. */
  blocked = $state<Record<string, string>>({})
  // Where a unit was dropped, until Go's new layout arrives. The layout may put the unit somewhere else (a drop
  // that reorders, or into a lane, is placed by the layout, not by the pointer), so any newer layout replaces it.
  #pending = $state<Record<string, { x: number; y: number }>>({})
  #pendingBase: unknown = null
  #pendingTimer: ReturnType<typeof setTimeout> | undefined
  #press: Press | null = null
  readonly #d: GestureDeps

  constructor(d: GestureDeps) {
    this.#d = d
  }

  get link(): Link | null {
    return this.#link
  }

  /** Where a dropped unit was put, until the layout answers; undefined once it has (or after a second). */
  droppedAt(id: string): { x: number; y: number } | undefined {
    return this.#pendingBase === this.#d.diagram() ? this.#pending[id] : undefined
  }

  /** Where a unit was last dropped, whether or not the layout has answered: what the cards glide from. */
  heldAt(id: string): { x: number; y: number } | undefined {
    return this.#pending[id]
  }

  /** A drag, a lifted card or a link is in progress (Esc lets go of it). */
  get active(): boolean {
    return !!(this.#link || this.ghost || this.moving || this.#press?.dragging)
  }

  #holdDrop(id: string, at: { x: number; y: number }) {
    this.#pending[id] = at
    this.#pendingBase = this.#d.diagram()
    clearTimeout(this.#pendingTimer)
    this.#pendingTimer = setTimeout(() => (this.#pending = {}), 1000) // a drop Go refused changes no layout
  }

  #setLink(l: Link | null) {
    this.#link = l
    if (!l) this.blocked = {}
  }

  async #askTargets(u: Unit, port: string | undefined, data: boolean) {
    this.blocked = {}
    const ask = this.#d.actions().wireTargets
    if (!ask) return
    // The same steps the drop will name: a plain port waits for the unit's last step, an outcome port for its core.
    const fromNode = data ? u.nodes[0] : port && port !== 'done' ? coreOf(u) : u.nodes[u.nodes.length - 1]
    try {
      const targets = await ask(fromNode, (data ? 'data' : 'wait') as WireKind)
      if (this.#link?.from === u.id) this.blocked = blockedUnits(this.#d.diagram().units, targets, u.id)
    } catch {
      this.blocked = {} // no answer: nothing is dimmed, and Go still refuses the drop
    }
  }

  // A press on the empty canvas starts a pan and decides nothing yet: whether it was a click (it ended where it began) or a
  // drag is known on release. A drag moves the view and leaves the open box and the selection alone.
  onbackground = (e: PointerEvent) => {
    if (e.button === 2) return // a right click is for a menu, not a pan
    this.#d.vp.stop() // a pan starts from what is on screen, part of the way through a glide or not
    const v = this.#d.vp.view
    this.#press = { kind: 'pan', sx: e.clientX, sy: e.clientY, vx: v.x, vy: v.y, dragging: true, background: true }
    this.#d.svg().setPointerCapture(e.pointerId)
  }

  /** A press on a card whose step has been selected: it pans when Edit is off, else it may drag or lift. `lift`: one card of a strip is lifted out. */
  pressUnit(e: PointerEvent, u: Unit, step: string, lift: boolean) {
    const v = this.#d.vp.view
    if (!this.#d.editable()) {
      this.#press = { kind: 'pan', sx: e.clientX, sy: e.clientY, vx: v.x, vy: v.y, dragging: false, locked: true }
    } else {
      this.#press = { kind: 'unit', sx: e.clientX, sy: e.clientY, vx: v.x, vy: v.y, unit: u, step, lift, dragging: false }
    }
    this.#d.svg().setPointerCapture(e.pointerId)
  }

  startLink(e: PointerEvent, u: Unit, port: string, ports: string[]) {
    const c = this.#d.vp.toCanvas(e.clientX, e.clientY)!
    this.#setLink({ from: u.id, x: c.x, y: c.y, port, ports })
    void this.#askTargets(u, port, false)
    this.#d.svg().setPointerCapture(e.pointerId)
  }

  startWire(e: PointerEvent, u: Unit) {
    const c = this.#d.vp.toCanvas(e.clientX, e.clientY)!
    this.#setLink({ from: u.id, x: c.x, y: c.y, data: true })
    void this.#askTargets(u, undefined, true)
    this.#d.svg().setPointerCapture(e.pointerId)
  }

  #info(e: PointerEvent, p: Press): DragInfo {
    const k = this.#d.vp.view.k
    const c = this.#d.vp.toCanvas(e.clientX, e.clientY) ?? { x: 0, y: 0, snap: SNAP_PX / k }
    const dx = (e.clientX - p.sx) / k
    const dy = (e.clientY - p.sy) / k
    return { unit: p.unit!.id, step: p.step!, lift: !!p.lift, x: c.x, y: c.y, snap: c.snap, atX: Math.round(p.unit!.x + dx), atY: Math.round(p.unit!.y + dy) }
  }

  onmove = (e: PointerEvent) => {
    const link = this.#link
    if (link) {
      const c = this.#d.vp.toCanvas(e.clientX, e.clientY)
      if (c) this.#link = { ...link, x: c.x, y: c.y }
      return
    }
    const p = this.#press
    if (!p) return
    const dx = e.clientX - p.sx
    const dy = e.clientY - p.sy
    if (p.kind === 'pan') {
      if (p.locked && !p.told && Math.hypot(dx, dy) >= DRAG_THRESHOLD) {
        p.told = true
        this.#d.actions().onlocked?.()
      }
      this.#d.vp.set({ ...this.#d.vp.view, x: p.vx + dx, y: p.vy + dy })
      return
    }
    if (!p.dragging && Math.hypot(dx, dy) < DRAG_THRESHOLD) return
    p.dragging = true
    const i = this.#info(e, p)
    if (p.lift) this.ghost = { step: p.step!, x: i.x, y: i.y }
    else this.moving = { id: p.unit!.id, dx: dx / this.#d.vp.view.k, dy: dy / this.#d.vp.view.k }
    this.#d.actions().ondrag(i)
  }

  onrelease = (e: PointerEvent) => {
    const a = this.#d.actions()
    const link = this.#link
    if (link) {
      const target = this.#d.unitAt(link.x, link.y)
      const port = link.port
      const ports = link.ports ?? (port ? [port] : [])
      this.#setLink(null)
      if (target && target.id !== link.from) {
        const from = this.#d.byId().get(link.from)!
        if (link.data) a.ondata?.(from.nodes[0], target.nodes[0], e.clientX, e.clientY)
        else if ((port && port !== 'done') || ports.length > 1) for (const p of ports) a.onoutcome?.(coreOf(from), outcomeOfPort(p), target.nodes[0])
        else void a.onconnect(link.from, target.id)
      }
      return
    }
    const p = this.#press
    this.#press = null
    if (p?.kind === 'pan' && p.background && wasClick(p.sx, p.sy, e.clientX, e.clientY, DRAG_THRESHOLD)) this.#d.backgroundClicked()
    if (p?.kind === 'unit' && p.dragging) {
      const i = this.#info(e, p)
      if (!p.lift) this.#holdDrop(p.unit!.id, { x: i.atX, y: i.atY })
      a.ondrop(i)
    }
    this.moving = null
    this.ghost = null
  }

  /** Lets go of a drag in progress as if it had never started: the pointer-up that follows finds nothing to drop. */
  cancel = () => {
    this.#setLink(null)
    this.#press = null
    this.moving = null
    this.ghost = null
    this.#d.actions().oncancel()
  }
}

/** True for a unit that a lifted strip card would come out of: a strip of several cards, or an action of a request block, when Alt is not held. */
export function liftsOut(u: Unit, step: string, altKey: boolean): boolean {
  return !altKey && ((u.kind === 'strip' && !u.collapsed && u.nodes.length > 1) || (isBlock(u) && step !== u.nodes[u.core ?? 0]))
}

/** A WebKit pinch event (GestureEvent): where the pointer is and how far the fingers have spread. */
interface GestureLike extends Event {
  clientX: number
  clientY: number
  scale: number
}

function isGesture(e: Event): e is GestureLike {
  return 'scale' in e && 'clientX' in e && 'clientY' in e
}
