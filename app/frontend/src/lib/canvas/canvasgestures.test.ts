// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { DRAG_THRESHOLD, Gestures, MAX_K, MIN_K, SNAP_PX, Viewport, liftsOut, type GestureDeps } from './canvasgestures.svelte'
import type { CanvasActions, CanvasView } from './canvasactions'
import type { Unit } from '$lib/app/types'

// The pointer gestures of the flow canvas over a made-up svg: where the view looks after a zoom or a pan, when a press
// is a click and when it is a drag, and what a link dropped on a card (or on nothing) asks for.

const svg = () =>
  ({
    clientWidth: 800,
    clientHeight: 500,
    setPointerCapture: vi.fn(),
    getBoundingClientRect: () => ({ left: 100, top: 50, right: 900, bottom: 550, width: 800, height: 500 }),
  }) as unknown as SVGSVGElement

const unit = (id: string, x = 0, y = 0, patch: Partial<Unit> = {}): Unit => ({ id, x, y, w: 100, h: 40, kind: 'step', nodes: [`n-${id}`], ...patch }) as unknown as Unit
const ptr = (clientX: number, clientY: number, patch: Partial<PointerEvent> = {}) => ({ clientX, clientY, button: 0, pointerId: 1, ...patch }) as PointerEvent

describe('Viewport', () => {
  let seen: CanvasView[]
  let vp: Viewport

  beforeEach(() => {
    seen = []
    vp = new Viewport(svg, { x: 0, y: 0, k: 1 }, () => (v) => seen.push(v))
  })

  it('Given a pan When panBy is called Then the view moves by that much and the parent hears of it', () => {
    vp.panBy(30, -10)

    expect(vp.view).toEqual({ x: 30, y: -10, k: 1 })
    expect(seen).toEqual([{ x: 30, y: -10, k: 1 }])
    expect(vp.moving).toBe(true)
  })

  it('Given a point under the pointer When the view zooms about it Then that point stays where it was', () => {
    vp.zoomAt(200, 100, 2)

    const v = vp.view
    expect(v.k).toBe(2)
    expect((200 - v.x) / v.k).toBeCloseTo(200)
    expect((100 - v.y) / v.k).toBeCloseTo(100)
  })

  it('Given a zoom far past the limits When it is asked Then the zoom stops at the smallest and the largest', () => {
    vp.zoomAt(0, 0, 1000)
    expect(vp.view.k).toBe(MAX_K)

    vp.zoomAt(0, 0, 1e-9)

    expect(vp.view.k).toBe(MIN_K)
  })

  it('Given the − and + buttons When the view zooms about the middle Then the middle of the canvas does not move', () => {
    vp.zoomCentre(2)

    expect((400 - vp.view.x) / vp.view.k).toBeCloseTo(400)
    expect((250 - vp.view.y) / vp.view.k).toBeCloseTo(250)
  })

  it('Given a canvas point When it is centred on Then it sits in the middle of the canvas at the zoom it has', () => {
    vp.zoomAt(0, 0, 2)

    vp.centreOn(300, 200)

    expect(300 * vp.view.k + vp.view.x).toBeCloseTo(vp.size.w / 2)
    expect(200 * vp.view.k + vp.view.y).toBeCloseTo(vp.size.h / 2)
  })

  it('Given a client point When it is turned into a canvas point Then pan, zoom and the canvas offset are undone, with the snap distance in canvas units', () => {
    vp.set({ x: 10, y: 20, k: 2 })

    const c = vp.toCanvas(100 + 10 + 60, 50 + 20 + 40)

    expect(c).toEqual({ x: 30, y: 20, snap: SNAP_PX / 2 })
  })

  it('Given a point outside the canvas When it is turned into a canvas point Then there is none', () => {
    expect(vp.toCanvas(99, 100)).toBeNull()
    expect(vp.toCanvas(500, 551)).toBeNull()
    expect(vp.toCanvas(901, 100)).toBeNull()
  })

  it('Given a mouse wheel When it turns Then the canvas zooms about the pointer and the page does not scroll', () => {
    const e = { deltaY: -100, deltaX: 0, deltaMode: 0, ctrlKey: false, clientX: 300, clientY: 150, preventDefault: vi.fn() } as unknown as WheelEvent

    vp.onwheel(e)

    expect(e.preventDefault).toHaveBeenCalled()
    expect(vp.view.k).not.toBe(1)
  })

  it('Given a view given at the start When the viewport is made Then it starts there, and with none it starts at its default', () => {
    expect(new Viewport(svg, { x: 5, y: 6, k: 0.5 }, () => undefined).view).toEqual({ x: 5, y: 6, k: 0.5 })
    expect(new Viewport(svg, null, () => undefined).view.k).toBe(1)
  })
})

describe('Gestures', () => {
  let actions: Required<Pick<CanvasActions, 'ondrag' | 'ondrop' | 'oncancel' | 'onconnect' | 'ondata' | 'onoutcome' | 'onlocked'>> & CanvasActions
  let vp: Viewport
  let editable: boolean
  let backgroundClicked: () => void
  let units: Unit[]
  let diagram: { units: Unit[] }
  let g: Gestures

  beforeEach(() => {
    actions = {
      onselect: vi.fn(),
      onconnect: vi.fn(),
      oncollapse: vi.fn(),
      ondrag: vi.fn(),
      ondrop: vi.fn(),
      oncancel: vi.fn(),
      ondata: vi.fn(),
      onoutcome: vi.fn(),
      onlocked: vi.fn(),
    }
    vp = new Viewport(svg, { x: 0, y: 0, k: 1 }, () => undefined)
    editable = true
    backgroundClicked = vi.fn()
    units = [unit('a', 0, 0), unit('b', 300, 0)]
    diagram = { units }
    const deps: GestureDeps = {
      svg,
      vp,
      actions: () => actions,
      editable: () => editable,
      diagram: () => diagram as never,
      byId: () => new Map(units.map((u) => [u.id, u])),
      unitAt: (x, y) => units.find((u) => x >= u.x && x <= u.x + u.w && y >= u.y && y <= u.y + u.h),
      backgroundClicked,
    }
    g = new Gestures(deps)
  })

  it('Given a press on the empty canvas When it ends where it began Then it is a click on the background', () => {
    g.onbackground(ptr(200, 200))
    g.onrelease(ptr(201, 200))

    expect(backgroundClicked).toHaveBeenCalledTimes(1)
  })

  it('Given a press on the empty canvas When the pointer travels Then the view pans with it and it is not a click', () => {
    g.onbackground(ptr(200, 200))
    g.onmove(ptr(260, 230))
    g.onrelease(ptr(260, 230))

    expect(vp.view).toMatchObject({ x: 60, y: 30 })
    expect(backgroundClicked).not.toHaveBeenCalled()
  })

  it('Given a right click on the empty canvas When it is pressed Then nothing starts, for the menu is its job', () => {
    g.onbackground(ptr(200, 200, { button: 2 }))
    g.onmove(ptr(260, 230))

    expect(vp.view).toMatchObject({ x: 0, y: 0 })
    expect(g.active).toBe(false)
  })

  it('Given a press on a card When the pointer moves less than the threshold Then nothing is dragged', () => {
    g.pressUnit(ptr(10, 10), units[0], 'n-a', false)

    g.onmove(ptr(10 + DRAG_THRESHOLD - 1, 10))

    expect(actions.ondrag).not.toHaveBeenCalled()
    expect(g.moving).toBeNull()
    expect(g.active).toBe(false)
  })

  it('Given a press on a card When the pointer moves past the threshold Then the card moves with it and the canvas is told', () => {
    vp.set({ x: 0, y: 0, k: 2 })
    g.pressUnit(ptr(10, 10), units[0], 'n-a', false)

    g.onmove(ptr(50, 30))

    expect(g.moving).toEqual({ id: 'a', dx: 20, dy: 10 })
    expect(g.active).toBe(true)
    expect(actions.ondrag).toHaveBeenCalledTimes(1)
    expect(actions.ondrag).toHaveBeenCalledWith(expect.objectContaining({ unit: 'a', step: 'n-a', lift: false, atX: 20, atY: 10 }))
  })

  it('Given a dragged card When it is released Then the drop is reported once and remembered until the layout answers', () => {
    g.pressUnit(ptr(10, 10), units[0], 'n-a', false)
    g.onmove(ptr(60, 10))

    g.onrelease(ptr(60, 10))

    expect(actions.ondrop).toHaveBeenCalledTimes(1)
    expect(actions.ondrop).toHaveBeenCalledWith(expect.objectContaining({ unit: 'a', atX: 50, atY: 0 }))
    expect(g.droppedAt('a')).toEqual({ x: 50, y: 0 })
    expect(g.heldAt('a')).toEqual({ x: 50, y: 0 })
    expect(g.moving).toBeNull()
    expect(g.active).toBe(false)
  })

  it('Given a drop that Go answers with a new layout When the diagram changes Then the remembered place is let go', () => {
    g.pressUnit(ptr(10, 10), units[0], 'n-a', false)
    g.onmove(ptr(60, 10))
    g.onrelease(ptr(60, 10))

    expect(g.droppedAt('a')).toEqual({ x: 50, y: 0 })
    diagram = { units: [unit('a', 80, 0), unit('b', 300, 0)] }

    expect(g.droppedAt('a')).toBeUndefined()
    expect(g.heldAt('a')).toEqual({ x: 50, y: 0 })
  })

  it('Given a press on a card that did not move When it is released Then no drop is reported', () => {
    g.pressUnit(ptr(10, 10), units[0], 'n-a', false)

    g.onrelease(ptr(11, 10))

    expect(actions.ondrop).not.toHaveBeenCalled()
  })

  it('Given a card lifted out of a strip When it is dragged Then a ghost follows the pointer and is not remembered as a drop place', () => {
    g.pressUnit(ptr(10, 10), units[0], 'n-a', true)

    g.onmove(ptr(200, 100))

    expect(g.ghost).toMatchObject({ step: 'n-a' })
    expect(g.moving).toBeNull()
    g.onrelease(ptr(200, 100))
    expect(actions.ondrop).toHaveBeenCalledWith(expect.objectContaining({ lift: true }))
    expect(g.heldAt('a')).toBeUndefined()
    expect(g.ghost).toBeNull()
  })

  it('Given Edit is off When a card is dragged Then the canvas pans, the person is told once, and nothing is dropped', () => {
    // Before: n/a. A locked flow must not be changed by a drag, and must say why nothing moved.
    editable = false
    g.pressUnit(ptr(10, 10), units[0], 'n-a', false)

    g.onmove(ptr(40, 10))
    g.onmove(ptr(70, 10))
    g.onrelease(ptr(70, 10))

    expect(actions.onlocked).toHaveBeenCalledTimes(1)
    expect(vp.view.x).toBe(60)
    expect(actions.ondrag).not.toHaveBeenCalled()
    expect(actions.ondrop).not.toHaveBeenCalled()
  })

  it('Given a drag in progress When it is cancelled Then it stops as if it never began, and the release drops nothing', () => {
    g.pressUnit(ptr(10, 10), units[0], 'n-a', false)
    g.onmove(ptr(60, 10))

    g.cancel()
    g.onrelease(ptr(60, 10))

    expect(actions.oncancel).toHaveBeenCalledTimes(1)
    expect(actions.ondrop).not.toHaveBeenCalled()
    expect(g.active).toBe(false)
  })
})

describe('Gestures: drawing a link', () => {
  let actions: CanvasActions
  let units: Unit[]
  let g: Gestures

  beforeEach(() => {
    actions = { onselect: vi.fn(), onconnect: vi.fn(), oncollapse: vi.fn(), ondrag: vi.fn(), ondrop: vi.fn(), oncancel: vi.fn(), ondata: vi.fn(), onoutcome: vi.fn() }
    const vp = new Viewport(svg, { x: 0, y: 0, k: 1 }, () => undefined)
    units = [unit('a', 0, 0), unit('b', 300, 0)]
    g = new Gestures({
      svg,
      vp,
      actions: () => actions,
      editable: () => true,
      diagram: () => ({ units }) as never,
      byId: () => new Map(units.map((u) => [u.id, u])),
      unitAt: (x, y) => units.find((u) => x >= u.x && x <= u.x + u.w && y >= u.y && y <= u.y + u.h),
      backgroundClicked: () => {},
    })
  })

  // The canvas starts 100 px from the left and 50 px from the top of the window.
  const over = (cx: number, cy: number) => ptr(100 + cx, 50 + cy)

  it('Given a link started from a card When it is released over another card Then the two are connected', () => {
    g.startLink(over(110, 20), units[0], 'done', ['done'])
    expect(g.link).toMatchObject({ from: 'a' })

    g.onmove(over(320, 20))
    g.onrelease(over(320, 20))

    expect(actions.onconnect).toHaveBeenCalledWith('a', 'b')
    expect(g.link).toBeNull()
  })

  it('Given a link When it is released over nothing Then nothing is connected', () => {
    g.startLink(over(110, 20), units[0], 'done', ['done'])

    g.onmove(over(600, 300))
    g.onrelease(over(600, 300))

    expect(actions.onconnect).not.toHaveBeenCalled()
    expect(g.link).toBeNull()
  })

  it('Given a link When it is released over its own card Then nothing is connected', () => {
    g.startLink(over(110, 20), units[0], 'done', ['done'])

    g.onrelease(over(50, 20))

    expect(actions.onconnect).not.toHaveBeenCalled()
  })

  it('Given a failure port When its link is released over a card Then the outcome is wired to that card, not a plain connection', () => {
    g.startLink(over(110, 20), units[0], 'fail', ['fail'])

    g.onmove(over(320, 20))
    g.onrelease(over(320, 20))

    expect(actions.onoutcome).toHaveBeenCalledWith('n-a', 'failure', 'n-b')
    expect(actions.onconnect).not.toHaveBeenCalled()
  })

  it('Given a value wire When it is released over a card Then the value is wired between the two steps', () => {
    g.startWire(over(110, 20), units[0])
    expect(g.link).toMatchObject({ from: 'a', data: true })

    g.onmove(over(320, 20))
    g.onrelease(over(320, 20))

    expect(actions.ondata).toHaveBeenCalledWith('n-a', 'n-b', 420, 70)
    expect(actions.onconnect).not.toHaveBeenCalled()
  })

  it('Given Go says which cards cannot take the link When it starts Then they are listed with why, and cleared when it ends', async () => {
    actions.wireTargets = vi.fn(async () => [{ id: 'n-b', ok: false, reason: 'a loop: b already waits for a' }])

    g.startLink(over(110, 20), units[0], 'done', ['done'])
    await vi.waitFor(() => expect(g.blocked).toEqual({ b: 'a loop: b already waits for a' }))
    g.onrelease(over(600, 300))

    expect(g.blocked).toEqual({})
  })

  it('Given Go cannot answer which cards are blocked When the link starts Then nothing is dimmed', async () => {
    actions.wireTargets = vi.fn(async () => Promise.reject(new Error('no answer')))

    g.startLink(over(110, 20), units[0], 'done', ['done'])
    await Promise.resolve()

    expect(g.blocked).toEqual({})
  })

  it('Given a link in progress When it is cancelled Then it is dropped without connecting', () => {
    g.startLink(over(110, 20), units[0], 'done', ['done'])

    g.cancel()

    expect(g.link).toBeNull()
    expect(g.active).toBe(false)
    expect(actions.oncancel).toHaveBeenCalled()
  })
})

describe('liftsOut', () => {
  const strip = (patch: Partial<Unit> = {}) => unit('s', 0, 0, { kind: 'strip', nodes: ['n1', 'n2'], collapsed: false, ...patch })

  it('Given a strip of several cards When a card is pressed Then it lifts out, unless Alt is held', () => {
    expect(liftsOut(strip(), 'n2', false)).toBe(true)
    expect(liftsOut(strip(), 'n2', true)).toBe(false)
  })

  it('Given a folded strip or a strip of one card When it is pressed Then nothing lifts out', () => {
    expect(liftsOut(strip({ collapsed: true }), 'n1', false)).toBe(false)
    expect(liftsOut(strip({ nodes: ['n1'] }), 'n1', false)).toBe(false)
  })

  it('Given a request block When an action other than its core is pressed Then it lifts out, and the core does not', () => {
    const block = unit('b', 0, 0, { kind: 'request', nodes: ['core', 'check'], core: 0 })

    expect(liftsOut(block, 'check', false)).toBe(true)
    expect(liftsOut(block, 'core', false)).toBe(false)
  })
})
