import { describe, expect, it } from 'vitest'
import { Viewport } from './canvasgestures.svelte'

const view = () => new Viewport(() => undefined as unknown as SVGSVGElement, { x: 40, y: 60, k: 1 }, () => undefined)

// Before: the run panel opening under the canvas cut off the lower half of it, and the steps with it.
describe('a canvas that changes height', () => {
  it('Given it gets shorter Then what was in the middle stays in the middle', () => {
    const vp = view()
    vp.resized(900, 600)

    vp.resized(900, 400)

    expect(vp.view).toEqual({ x: 40, y: -40, k: 1 })
  })

  it('Given it is hidden and shown again Then the view is where it was', () => {
    const vp = view()
    vp.resized(900, 600)

    vp.resized(0, 0)
    vp.resized(900, 600)

    expect(vp.view).toEqual({ x: 40, y: 60, k: 1 })
  })
})
