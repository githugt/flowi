import { describe, expect, it } from 'vitest'
import type { Diagram, Unit } from '$lib/app/types'
import { between, freshUnits, glides } from './layoutglide'

const unit = (id: string, x: number, y = 0) => ({ id, x, y, w: 100, h: 40, nodes: [id] }) as unknown as Unit
const flow = (...units: Unit[]) => ({ units, edges: [], lanes: [] }) as unknown as Diagram

// Before: a step added or deleted redrew the flow in one frame, and it was hard to tell which card was the new one.
describe('cards gliding to a new layout', () => {
  it('draws a kept card on the way and a new one in its place', () => {
    const from = flow(unit('login', 0), unit('pay', 100))
    const to = flow(unit('login', 0), unit('create', 100), unit('pay', 200))

    const half = between(from, to, 0.5)

    expect(half.units.map((u) => u.x)).toEqual([0, 100, 150])
    expect([...freshUnits(from, to)]).toEqual(['create'])
  })

  it('glides for a card moved, added or deleted, not for the same layout again', () => {
    const two = flow(unit('a', 0), unit('b', 100))

    expect(glides(two, flow(unit('a', 0), unit('b', 160)))).toBe(true)
    expect(glides(two, flow(unit('a', 0), unit('b', 100), unit('c', 200)))).toBe(true)
    expect(glides(two, flow(unit('a', 0), unit('b', 100)))).toBe(false)
  })

  it('does not glide into another flow, or from an empty one', () => {
    expect(glides(flow(unit('a', 0), unit('b', 100)), flow(unit('x', 0), unit('y', 50)))).toBe(false)
    expect(glides(flow(), flow(unit('a', 0)))).toBe(false)
  })
})
