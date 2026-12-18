// The geometry of the flow canvas's arrows: where each card's ports are, which route an arrow takes and the path it is
// drawn along. Pure computation over the units as they are drawn now (a card being dragged is already at its new place),
// so dragging a step reshapes its arrows as it goes. It stays in TypeScript, not Go: it is re-run on every pointer move
// of a drag, with positions only the view knows.
import { CARD, portLine } from './card'
import { downPoints, roundedPath, routeCentre, squarePoints, turnsBack, type Pt } from './stackpath'
import type { Edge, Lane, Unit } from '$lib/app/types'

export interface GeomInput {
  units: Unit[]
  edges: Edge[]
  lanes: Lane[]
  /** Where each unit is drawn now (the unit's own place, or where a drag or a drop put it), by unit id. */
  pos: Map<string, Pt>
  /** The ids of the steps whose arrows are drawn as curves (the person chose it); square is the default. */
  curved: Set<string>
}

export interface Branch {
  d: string
  label: string
  lx: number
  ly: number
}

export interface DataArc extends Branch {
  hot: boolean
}

export function edgeGeometry(input: GeomInput) {
  const { units, edges, pos, curved } = input
  const byId = new Map(units.map((u) => [u.id, u]))
  const at = (u: Unit): Pt => pos.get(u.id) ?? { x: u.x, y: u.y }

  function portY(u: Unit): number {
    if (u.card) return at(u).y + CARD.inPort
    return at(u).y + (u.kind === 'container' ? (u.headW ? 32 : 20) : u.kind === 'request' ? (u.above ?? 0) + 32 : 24)
  }

  /** The y of a card's port `id` (the in port's line for a unit that is not a card or has no such port). */
  function portYOf(u: Unit, id?: string): number {
    return u.card && id ? portLine(at(u).y, u.ports, id) : portY(u)
  }

  /** The x the arrows that leave a unit start from: its right edge, or a loop's card's (the box under it is wider). */
  const exitX = (u: Unit) => at(u).x + (u.boxed ? (u.headW ?? u.w) : u.w)

  const portIndex = (a: Unit, e: Edge) => Math.max(a.ports?.indexOf(e.fromPort ?? '') ?? 0, 0)

  /** The corners of an arrow between two steps stacked in a loop's box. */
  function downRoute(e: Edge): Pt[] | null {
    const a = byId.get(e.from)
    const b = byId.get(e.to)
    if (!a || !b) return null
    return downPoints({ x: exitX(a), y: portYOf(a, e.fromPort) }, { x: at(b).x, y: portY(b) }, at(a).y + a.h, at(b).y, portIndex(a, e))
  }

  /** The arrow's ends, its cards and its port as the square routes want them. */
  function ends(e: Edge) {
    const a = byId.get(e.from)
    const b = byId.get(e.to)
    if (!a || !b || (e.fail && !a.card)) return null
    const span = (u: Unit) => ({ top: at(u).y, bottom: at(u).y + u.h })
    return { a, b, from: { x: exitX(a), y: portYOf(a, e.fromPort) }, to: { x: at(b).x, y: portY(b) }, sa: span(a), sb: span(b), port: portIndex(a, e) }
  }

  // Several arrows into one step would run down the same line beside it. Each takes a lane of its own, ordered so that
  // none crosses another: for an arrow that steps up or down to a step on its right, the arrow from furthest away takes
  // the lane by the step (a nearer one's level run would cross it otherwise); for one that goes round the cards, the
  // nearest does (its way back crosses the others' otherwise). They join only on the short stretch into the port.
  const lanes = (() => {
    const into = new Map<string, { e: Edge; dist: number; back: boolean }[]>()
    for (const e of edges) {
      const g = !e.into && !e.down && ends(e)
      if (!g || curved.has(g.a.id)) continue
      const route = squarePoints(g.from, g.to, g.sa, g.sb, g.port)
      if (route.length < 4) continue // straight: nothing runs beside the step
      const back = turnsBack(g.from.x, g.to.x)
      const dist = Math.abs((back ? route[2].y : g.from.y) - g.to.y)
      into.set(e.to, [...(into.get(e.to) ?? []), { e, dist, back }])
    }
    const out = new Map<Edge, number>()
    for (const list of into.values()) {
      const order = (x: { dist: number; back: boolean }, y: { dist: number; back: boolean }) => (x.back ? x.dist - y.dist : y.dist - x.dist)
      const stepped = list.filter((x) => !x.back).sort(order)
      const round = list.filter((x) => x.back).sort(order)
      for (const [i, x] of [...stepped, ...round].entries()) out.set(x.e, i)
    }
    return out
  })()

  /**
   * The corners of an arrow that is drawn with square corners instead of a curve: one between steps stacked in a loop's
   * box, and by default every other (the person can choose curves for a step's arrows, which are then null here). A step
   * put behind or beside the one it follows gets a way round the cards, since a curve there swings out and back through
   * them.
   */
  function routeOf(e: Edge): Pt[] | null {
    if (e.down) return downRoute(e)
    const g = ends(e)
    if (!g || curved.has(g.a.id)) return null
    return squarePoints(g.from, g.to, g.sa, g.sb, g.port, lanes.get(e) ?? 0)
  }

  /** Where the middle of an arrow is: on its middle stretch for a squared one, halfway along the way else. */
  function routeMid(e: Edge, a: Unit, b: Unit): Pt {
    const route = routeOf(e)
    if (route) return routeCentre(route)
    return { x: (exitX(a) + at(b).x) / 2, y: (portY(a) + portY(b)) / 2 }
  }

  /** A container drawn as a card has an arrow to each of its lanes, labelled with what takes it. */
  function branchArrows(laneList: Lane[]): Branch[] {
    const out: Branch[] = []
    for (const l of laneList) {
      const c = byId.get(l.container)
      if (!c?.headW || c.boxed) continue // a loop's steps are in a box under its card: no arrow beside it
      const x1 = at(c).x + c.headW
      const y1 = portYOf(c, l.port)
      const x2 = l.x
      const y2 = l.portY
      const mid = Math.max(20, Math.abs(x2 - x1) / 2)
      out.push({ d: `M${x1},${y1} C${x1 + mid},${y1} ${x2 - mid},${y2} ${x2},${y2}`, label: c.card ? '' : l.label.length > 22 ? l.label.slice(0, 21) + '…' : l.label, lx: x1 + 8, ly: y2 - 8 })
    }
    return out
  }

  /** Data edges: a value one card makes and another reads, as a dotted arc under the cards. `hot` when a selected step is at an end. */
  function dataArcs(data: { from: string; to: string; label: string }[], selected: Set<string>): DataArc[] {
    const out: DataArc[] = []
    for (const e of data) {
      const a = byId.get(e.from)
      const b = byId.get(e.to)
      if (!a || !b) continue
      const x1 = at(a).x + a.w / 2
      const y1 = at(a).y + a.h
      const x2 = at(b).x + b.w / 2
      const y2 = at(b).y + b.h
      const drop = 36 + Math.min(60, Math.abs(x2 - x1) / 8)
      const hot = a.nodes.some((n) => selected.has(n)) || b.nodes.some((n) => selected.has(n))
      if (curved.has(a.id)) {
        // One depth for both control points, below the lower of the two ends: a cord hung between them, level in the middle
        // and leaving and entering straight. Before: each control point hung `drop` under its own end, so when the cards
        // were of different heights the curve was lopsided and came into the higher one in a hook.
        const hang = Math.max(y1, y2) + drop
        const sag = (6 * hang + y1 + y2 + 4) / 8 // where the curve is at its lowest, halfway along
        out.push({ d: `M${x1},${y1} C${x1},${hang} ${x2},${hang} ${x2},${y2 + 4}`, label: e.label, lx: (x1 + x2) / 2, ly: sag + 14, hot })
        continue
      }
      // Squared, like the arrows between steps: down from the one, across under both, up into the other.
      // Before: always a Bezier, so with the arrows set to squared this was the one curved line on the canvas.
      const low = Math.max(y1, y2) + drop * 0.75
      out.push({ d: roundedPath([{ x: x1, y: y1 }, { x: x1, y: low }, { x: x2, y: low }, { x: x2, y: y2 + 4 }]), label: e.label, lx: (x1 + x2) / 2, ly: low - 6, hot })
    }
    return out
  }

  /** Where the label of an edge goes: halfway along it. */
  function edgeMid(e: Edge): Pt | null {
    const a = byId.get(e.from)
    const b = byId.get(e.to)
    if (!a || !b) return null
    const m = routeMid(e, a, b)
    return { x: m.x, y: m.y - 7 }
  }

  /** A failure route from a strip leaves from the bottom edge of the step. */
  function failPath(e: Edge): string {
    const a = byId.get(e.from)
    const b = byId.get(e.to)
    if (!a || !b) return ''
    const x1 = at(a).x + a.w / 2
    const y1 = at(a).y + a.h
    const x2 = at(b).x
    const y2 = portY(b)
    const drop = Math.max(36, Math.abs(y2 - y1) / 2)
    const lead = Math.max(30, Math.abs(x2 - x1) / 3)
    return `M${x1},${y1} C${x1},${y1 + drop} ${x2 - lead},${y2} ${x2},${y2}`
  }

  function edgePath(e: Edge): string {
    const a = byId.get(e.from)
    const b = byId.get(e.to)
    if (!a || !b) return ''
    if (e.fail && !a.card) return failPath(e)
    const route = routeOf(e)
    if (route) return roundedPath(route)
    const x1 = exitX(a)
    const y1 = portYOf(a, e.fromPort)
    const x2 = at(b).x
    const y2 = portY(b)
    const mid = Math.max(30, Math.abs(x2 - x1) / 2)
    return `M${x1},${y1} C${x1 + mid},${y1} ${x2 - mid},${y2} ${x2},${y2}`
  }

  /** The middle of an arrow, where its switches go: a curve with level ends passes through the average of them. */
  function edgeCentre(e: Edge): Pt | null {
    const a = byId.get(e.from)
    const b = byId.get(e.to)
    if (!a || !b) return null
    if (routeOf(e)) return routeMid(e, a, b)
    const failFromStrip = e.fail && !a.card
    const x1 = failFromStrip ? at(a).x + a.w / 2 : exitX(a)
    const y1 = failFromStrip ? at(a).y + a.h : portYOf(a, e.fromPort)
    return { x: (x1 + at(b).x) / 2, y: (y1 + portY(b)) / 2 }
  }

  return { portY, portYOf, exitX, routeOf, routeMid, branchArrows, dataArcs, edgeMid, edgePath, edgeCentre }
}

export type EdgeGeometry = ReturnType<typeof edgeGeometry>

/** A Bezier between two points, with level tangents (the arrows out of Start and into End). */
export function curve(x1: number, y1: number, x2: number, y2: number): string {
  const mid = (x1 + x2) / 2
  return `M${x1},${y1} C${mid},${y1} ${mid},${y2} ${x2},${y2}`
}
