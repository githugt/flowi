// When the layout answers with cards in new places (a step added, deleted or moved), they are drawn gliding there and
// new ones fade in, so the eye can tell what changed. The whole diagram is mixed, so arrows, lanes and groups follow.
import type { Diagram } from '$lib/app/types'

// A larger flow is not redrawn on every frame: it takes its new places at once.
const MOST_UNITS = 150

/** The ids of the units that were not there before. */
export function freshUnits(from: Diagram, to: Diagram): Set<string> {
  const had = new Set(from.units.map((u) => u.id))
  return new Set(to.units.filter((u) => !had.has(u.id)).map((u) => u.id))
}

/**
 * Whether going from one layout to the next is worth showing: something moved or arrived, and most of what was there
 * still is (another flow, or a rewrite of this one, is not a move).
 */
export function glides(from: Diagram, to: Diagram): boolean {
  if (!from.units.length || to.units.length > MOST_UNITS) return false
  const old = new Map(from.units.map((u) => [u.id, u]))
  const kept = to.units.filter((u) => old.has(u.id))
  if (kept.length * 2 < from.units.length) return false
  return kept.length < to.units.length || kept.some((u) => old.get(u.id)!.x !== u.x || old.get(u.id)!.y !== u.y)
}

type Box = { x: number; y: number; w: number; h: number }
const mix = <T extends Box>(a: Box | undefined, b: T, e: number): T =>
  a ? { ...b, x: a.x + (b.x - a.x) * e, y: a.y + (b.y - a.y) * e, w: a.w + (b.w - a.w) * e, h: a.h + (b.h - a.h) * e } : b

/** The layout `e` of the way (0 to 1) from `from` to `to`. What is only in `to` stands in its place. */
export function between(from: Diagram, to: Diagram, e: number): Diagram {
  const units = new Map(from.units.map((u) => [u.id, u]))
  const lanes = new Map((from.lanes ?? []).map((l) => [`${l.container}:${l.index}`, l]))
  const groups = new Map((from.groups ?? []).map((g) => [g.id, g]))
  return {
    ...to,
    // A card's size is its own at once: its words are laid out for it.
    units: to.units.map((u) => {
      const a = units.get(u.id)
      return a ? { ...u, x: a.x + (u.x - a.x) * e, y: a.y + (u.y - a.y) * e } : u
    }),
    lanes: (to.lanes ?? []).map((l) => mix(lanes.get(`${l.container}:${l.index}`), l, e)),
    groups: (to.groups ?? []).map((g) => mix(groups.get(g.id), g, e)),
  }
}
