import { describe, expect, it } from 'vitest'
import { FIT_MARGIN, FIT_MIN_K, OPEN_FALLBACK_K, OPEN_WHOLE_MIN_K, fitView, openView } from './canvasfit'

// A 1600 x 900 canvas shows 1520 x 820 after the margin.
const W = 1600
const H = 900

describe('fitView', () => {
  it('fits a small flow exactly and centres it', () => {
    const extent = { x: 100, y: 50, w: 760, h: 410 }

    const v = fitView(extent, W, H)

    expect(v.k).toBeCloseTo(2, 5)
    expect(extent.x * v.k + v.x + (extent.w * v.k) / 2).toBeCloseTo(W / 2, 5)
    expect(extent.y * v.k + v.y + (extent.h * v.k) / 2).toBeCloseTo(H / 2, 5)
  })

  it('stops at the readable minimum on a wide flow and starts at its left end', () => {
    // Before: this came out at about 29% (1520 / 5200).
    const extent = { x: 20, y: 40, w: 5200, h: 400 }

    const v = fitView(extent, W, H)

    expect(v.k).toBe(FIT_MIN_K)
    expect(extent.x * v.k + v.x).toBeCloseTo(FIT_MARGIN, 5)
    expect(extent.y * v.k + v.y + (extent.h * v.k) / 2).toBeCloseTo(H / 2, 5)
  })

  it('does not clamp a flow that only just needs less than the minimum', () => {
    const extent = { x: 0, y: 0, w: 1520 / 0.8, h: 100 }

    const v = fitView(extent, W, H)

    expect(v.k).toBeCloseTo(0.8, 5)
  })

  it('returns the neutral view for an empty flow', () => {
    const v = fitView({ x: 0, y: 0, w: 0, h: 0 }, W, H)

    expect(v).toEqual({ x: FIT_MARGIN, y: FIT_MARGIN, k: 1 })
  })

  it('returns the neutral view while the canvas has no size', () => {
    const v = fitView({ x: 0, y: 0, w: 500, h: 300 }, 0, 0)

    expect(v.k).toBe(1)
  })

  it('stops at the readable minimum on a tall flow and starts at its top', () => {
    const extent = { x: 0, y: 10, w: 400, h: 4000 }

    const v = fitView(extent, W, H)

    expect(v.k).toBe(FIT_MIN_K)
    expect(extent.y * v.k + v.y).toBeCloseTo(FIT_MARGIN, 5)
    expect(extent.x * v.k + v.x + (extent.w * v.k) / 2).toBeCloseTo(W / 2, 5)
  })

  it('anchors both ends when the flow is too big both ways', () => {
    const extent = { x: 30, y: 20, w: 6000, h: 5000 }

    const v = fitView(extent, W, H)

    expect(v.k).toBe(FIT_MIN_K)
    expect(extent.x * v.k + v.x).toBeCloseTo(FIT_MARGIN, 5)
    expect(extent.y * v.k + v.y).toBeCloseTo(FIT_MARGIN, 5)
  })

  it('never zooms in past the maximum', () => {
    const v = fitView({ x: 0, y: 0, w: 10, h: 10 }, W, H)

    expect(v.k).toBe(3)
  })
})

describe('openView', () => {
  // Before: every flow opened at a zoom of at least 0.8 from its left end, so a flow of five steps had its last ones off screen.
  it('opens a flow that fits at a readable size whole, and centred', () => {
    const extent = { x: 0, y: 0, w: 2400, h: 400 }

    const v = openView(extent, W, H)

    expect(v.whole).toBe(true)
    expect(v.k).toBeCloseTo((W - 2 * FIT_MARGIN) / 2400, 5)
    expect(v.k).toBeGreaterThanOrEqual(OPEN_WHOLE_MIN_K)
    expect(extent.x * v.k + v.x).toBeGreaterThanOrEqual(FIT_MARGIN - 0.001)
    expect(extent.w * v.k + v.x).toBeLessThanOrEqual(W - FIT_MARGIN + 0.001)
  })
  it('does not open a small flow bigger than life', () => {
    expect(openView({ x: 0, y: 0, w: 500, h: 200 }, W, H).k).toBe(1)
  })
  it('opens a flow too big to read whole at the fallback zoom from its first step', () => {
    const extent = { x: 20, y: 40, w: 5200, h: 400 }

    const v = openView(extent, W, H)

    expect(v.whole).toBe(false)
    expect(v.k).toBe(OPEN_FALLBACK_K)
    expect(extent.x * v.k + v.x).toBeCloseTo(FIT_MARGIN, 5)
  })
  it('keeps a narrow window on the fallback rather than a zoom nobody can read', () => {
    expect(openView({ x: 0, y: 0, w: 2400, h: 400 }, 700, 600).whole).toBe(false)
  })
})
