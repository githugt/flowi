import { describe, expect, it } from 'vitest'
import { ACTION_W, STRIP_PAD, cell, neighbour, stepAt } from './canvasnav'
import type { Unit } from '$lib/app/types'

const unit = (id: string, x: number, y: number, extra: Partial<Unit> = {}): Unit => ({ id, kind: 'card', nodes: [id], types: [], path: id, lane: 0, x, y, w: 100, h: 60, ...extra })
const own = (u: Unit) => ({ x: u.x, y: u.y })

describe('neighbour', () => {
  const centre = unit('c', 300, 300)
  const all = [centre, unit('r', 500, 300), unit('far', 900, 300), unit('d', 300, 500), unit('l', 100, 300), unit('u', 300, 100), unit('rdiag', 500, 600)]

  it('picks the nearest card in each arrow key direction', () => {
    expect(neighbour(centre, 'ArrowRight', all, own)?.id).toBe('r')
    expect(neighbour(centre, 'ArrowLeft', all, own)?.id).toBe('l')
    expect(neighbour(centre, 'ArrowDown', all, own)?.id).toBe('d')
    expect(neighbour(centre, 'ArrowUp', all, own)?.id).toBe('u')
  })

  it('prefers a card in line over a nearer one off to the side', () => {
    const inline = unit('inline', 700, 300)
    const aside = unit('aside', 450, 450)

    expect(neighbour(centre, 'ArrowRight', [centre, inline, aside], own)?.id).toBe('inline')
  })

  it('finds nothing at the edge of the flow', () => {
    expect(neighbour(unit('r', 500, 300), 'ArrowRight', [unit('r', 500, 300), unit('l', 100, 300)], own)).toBeUndefined()
  })

  it('uses where a card is drawn now, not where the layout put it', () => {
    const moved = (u: Unit) => (u.id === 'r' ? { x: 300, y: 900 } : own(u))

    expect(neighbour(centre, 'ArrowDown', [centre, unit('r', 500, 300), unit('d', 300, 1500)], moved)?.id).toBe('r')
  })
})

describe('stepAt', () => {
  it('names the strip card under the pointer, clamped to its ends', () => {
    const strip = unit('s', 0, 0, { kind: 'strip', nodes: ['a', 'b', 'c'] })

    expect(stepAt(strip, STRIP_PAD / 2 + 1)).toBe('a')
    expect(stepAt(strip, STRIP_PAD / 2 + ACTION_W + 1)).toBe('b')
    expect(stepAt(strip, 9999)).toBe('c')
    expect(stepAt(strip, -50)).toBe('a')
  })

  it('names the request of a block when the pointer is outside every cell', () => {
    const block = unit('b', 0, 0, { kind: 'request', nodes: ['x', 'req'], core: 1 })

    expect(stepAt(block, -500, -500)).toBe('req')
    expect(cell(block, 1).w).toBe(220)
  })
})
