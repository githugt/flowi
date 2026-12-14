// Where things are inside a canvas unit, and which card the keyboard moves to. Pure: the canvas passes in the units
// and where they are drawn now.
import { clamp } from '$lib/format/clamp'
import type { Unit } from '$lib/app/types'

export const ACTION_W = 120 // keep in step with canvas.ActionW / StripPad
export const STRIP_PAD = 20
export const ATTACH_W = 100 // canvas.attachedW
export const REQUEST_W = 220

export interface Cell {
  x: number
  y: number
  w: number
  h: number
}

export const isBlock = (u: Unit) => u.kind === 'request' && u.nodes.length > 1

/** The step a unit's card is for (the request of a block, else its first step). */
export const coreOf = (u: Unit) => u.nodes[u.core ?? 0]

/** The cell of node i in a request block with attached actions, as the layout put it: beside the request, or in a stack above or below it. */
export function cell(u: Unit, i: number): Cell {
  const c = u.cells?.[i]
  if (c) return c
  const core = u.core ?? 0
  if (i < core) return { x: i * ATTACH_W, y: 0, w: ATTACH_W, h: u.h }
  if (i === core) return { x: core * ATTACH_W, y: 0, w: REQUEST_W, h: u.h }
  return { x: core * ATTACH_W + REQUEST_W + (i - core - 1) * ATTACH_W, y: 0, w: ATTACH_W, h: u.h }
}

/** A block with a stack above or below its request is drawn as the request's row and a card for each stacked action. */
export const stacked = (u: Unit, i: number) => isBlock(u) && i !== (u.core ?? 0) && cell(u, i).h < (u.cells?.[u.core ?? 0]?.h ?? u.h)

/** Which card of a strip (or action of a request block) the canvas point is on. */
export function stepAt(u: Unit, canvasX: number, canvasY = 0): string {
  if (isBlock(u)) {
    const x = canvasX - u.x
    const y = canvasY - u.y
    const i = u.nodes.findIndex((_, k) => {
      const c = cell(u, k)
      return x >= c.x && x < c.x + c.w && y >= c.y && y < c.y + c.h
    })
    return u.nodes[i < 0 ? (u.core ?? 0) : i]
  }
  if (u.kind !== 'strip' || u.collapsed) return u.nodes[0]
  const i = Math.floor((canvasX - u.x - STRIP_PAD / 2) / ACTION_W)
  return u.nodes[clamp(i, 0, u.nodes.length - 1)]
}

/** The nearest other card in a direction: it must lie that way from the centre, and across-the-way distance counts double. */
export function neighbour(from: Unit, key: string, candidates: Unit[], at: (u: Unit) => { x: number; y: number }): Unit | undefined {
  const centre = (u: Unit) => ({ x: at(u).x + u.w / 2, y: at(u).y + u.h / 2 })
  const c = centre(from)
  let best: Unit | undefined
  let bestScore = Infinity
  for (const u of candidates) {
    if (u.id === from.id) continue
    const o = centre(u)
    const along = key === 'ArrowRight' ? o.x - c.x : key === 'ArrowLeft' ? c.x - o.x : key === 'ArrowDown' ? o.y - c.y : c.y - o.y
    if (along <= 0) continue
    const across = key === 'ArrowRight' || key === 'ArrowLeft' ? Math.abs(o.y - c.y) : Math.abs(o.x - c.x)
    const score = along + across * 2
    if (score < bestScore) {
      best = u
      bestScore = score
    }
  }
  return best
}
