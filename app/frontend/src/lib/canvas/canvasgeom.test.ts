import { describe, expect, it } from 'vitest'
import { CARD } from './card'
import { curve, edgeGeometry } from './canvasgeom'
import type { Edge, Unit } from '$lib/app/types'

const unit = (id: string, x: number, y: number, extra: Partial<Unit> = {}): Unit => ({ id, kind: 'card', nodes: [id], types: ['request'], path: id, lane: 0, x, y, w: 200, h: 80, card: true, ports: ['done', 'fail'], ...extra })
const edge = (from: string, to: string, extra: Partial<Edge> = {}): Edge => ({ from, to, ...extra })

function geom(units: Unit[], edges: Edge[], moved: Record<string, { x: number; y: number }> = {}, curved: string[] = []) {
  const pos = new Map(units.map((u) => [u.id, moved[u.id] ?? { x: u.x, y: u.y }]))
  return edgeGeometry({ units, edges, lanes: [], pos, curved: new Set(curved) })
}

describe('edge geometry', () => {
  const a = unit('a', 0, 0)
  const b = unit('b', 400, 0)

  it('puts the in port of a card at its fixed offset and the exit at its right edge', () => {
    const g = geom([a, b], [])

    expect(g.portY(a)).toBe(CARD.inPort)
    expect(g.exitX(a)).toBe(200)
  })

  it('moves the ports and the path with a unit being dragged', () => {
    const e = edge('a', 'b')
    const still = geom([a, b], [e]).edgePath(e)

    const dragged = geom([a, b], [e], { b: { x: 400, y: 100 } }).edgePath(e)

    expect(dragged).not.toBe(still)
    expect(geom([a, b], [e], { b: { x: 400, y: 100 } }).portY(b)).toBe(100 + CARD.inPort)
  })

  it('draws a curve when the step chose curved arrows, and a squared route otherwise', () => {
    const e = edge('a', 'b')
    const lower = unit('b', 400, 120)

    const square = geom([a, lower], [e]).routeOf(e)
    const curved = geom([a, lower], [e], {}, ['a'])

    expect(square).not.toBeNull()
    expect(curved.routeOf(e)).toBeNull()
    expect(curved.edgePath(e)).toMatch(/^M200,23 C/)
  })

  it('gives each of several arrows into one step a lane of its own', () => {
    const c = unit('c', 0, 300)
    const target = unit('t', 400, 150)
    const e1 = edge('a', 't')
    const e2 = edge('c', 't')

    const g = geom([a, c, target], [e1, e2])

    expect(g.routeOf(e1)).not.toEqual(g.routeOf(e2))
  })

  it('returns nothing for an arrow to a unit that is not there', () => {
    const e = edge('a', 'gone')
    const g = geom([a], [e])

    expect(g.edgePath(e)).toBe('')
    expect(g.edgeMid(e)).toBeNull()
    expect(g.edgeCentre(e)).toBeNull()
  })

  it('marks a data arc hot when a selected step is at one end', () => {
    const g = geom([a, b], [])

    const arcs = g.dataArcs([{ from: 'a', to: 'b', label: 'token' }], new Set(['b']))

    expect(arcs).toHaveLength(1)
    expect(arcs[0].hot).toBe(true)
    expect(g.dataArcs([{ from: 'a', to: 'b', label: 'token' }], new Set()).at(0)?.hot).toBe(false)
  })

  it('draws a data arc with square corners, or as a curve when the step chose curved arrows', () => {
    // Before: always a Bezier, so with squared arrows it was the one curved line on the canvas.
    const data = [{ from: 'a', to: 'b', label: 'token' }]

    const square = geom([a, b], []).dataArcs(data, new Set())[0].d
    const curved = geom([a, b], [], {}, ['a']).dataArcs(data, new Set())[0].d

    expect(square).not.toContain('C')
    expect(square).toContain('Q')
    expect(curved).toMatch(/ C/)
  })

  it('hangs a curved data arc from one depth at both ends, so a taller card does not make it lopsided', () => {
    // Before: each control point hung under its own end, so cards of different heights gave a lopsided curve that hooked into the higher one.
    const tall = { ...a, h: a.h + 40 }
    const data = [{ from: 'a', to: 'b', label: 'token' }]

    const arc = geom([tall, b], [], { b: { x: 400, y: 100 } }, ['a']).dataArcs(data, new Set())[0]
    const m = /^M([\d.-]+),([\d.-]+) C([\d.-]+),([\d.-]+) ([\d.-]+),([\d.-]+) ([\d.-]+),([\d.-]+)$/.exec(arc.d)!.slice(1).map(Number)

    expect(m[3]).toBe(m[5]) // both control points at one depth
    expect(m[0]).toBe(m[2]) // leaves straight down
    expect(m[4]).toBe(m[6]) // and comes in straight up
    expect(arc.ly).toBeGreaterThan(Math.max(m[1], m[7])) // the label is under the curve
  })

  it('draws a level curve between Start, End and their cards', () => {
    expect(curve(0, 10, 100, 10)).toBe('M0,10 C50,10 50,10 100,10')
  })
})
