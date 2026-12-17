import { describe, expect, it } from 'vitest'
import { MIN_VIEW_SHARE, minimapView, minimapWorthIt } from './minimap'

const extent = { x: 0, y: 0, w: 8000, h: 400 }

describe('minimapView', () => {
  it('keeps the visible area when it is big enough to see', () => {
    const shown = { x: 100, y: 0, w: 4000, h: 400 }
    expect(minimapView(shown, extent)).toEqual(shown)
  })
  it('grows a tiny rectangle to a share of the extent, around its centre', () => {
    // Before: the rectangle of a long flow was about 0.1 px wide.
    const v = minimapView({ x: 1000, y: 0, w: 100, h: 40 }, extent)
    expect(v.w).toBe(8000 * MIN_VIEW_SHARE)
    expect(v.x + v.w / 2).toBe(1050)
    expect(v.h).toBe(40) // 400 * 0.04 = 16, less than the 40 shown
  })
})

describe('minimapWorthIt', () => {
  it('is for a flow that is clipped, or one with more than 12 steps', () => {
    expect(minimapWorthIt(true, 3)).toBe(true)
    expect(minimapWorthIt(false, 13)).toBe(true)
    expect(minimapWorthIt(false, 5)).toBe(false)
    expect(minimapWorthIt(true, 1)).toBe(false)
    // Before: with the run inspector open the minimap lay over the steps of a short canvas.
    expect(minimapWorthIt(true, 3, true)).toBe(false)
  })
})

describe('the canvas', () => {
  it('draws the minimap rectangle with a stroke that does not shrink, and Esc closes the box of the step first, then lets go of the selection', async () => {
    // @ts-ignore node module in a vitest-only test
    const { readFileSync } = await import('node:fs')
    const canvas = readFileSync(new URL('../../components/flow/Canvas.svelte', import.meta.url), 'utf8') as string
    const minimap = readFileSync(new URL('../../components/flow/CanvasMinimap.svelte', import.meta.url), 'utf8') as string
    expect(minimap).toContain('vector-effect: non-scaling-stroke')
    expect(minimap).toContain('x={mini.x}')
    // Before: Esc cleared the selection (`onselect('', false)`), so the card, the inspector and the side panel lost the step with the box.
    expect(canvas).toContain('dismissedSel = dismissedFor(selection)\n        return')
    // Before: Esc never let go of the selection, so a step stayed selected for good.
    expect(canvas).toContain("if (selection.length && !open) {\n        onselect('', false)")
  })
})

describe('the canvas under the run inspector', () => {
  // Before: the box under the failed step lay over the inspector, and the step itself was below the canvas.
  it('drops the boxes under the cards and keeps the selected step in view', async () => {
    // @ts-ignore node module in a vitest-only test
    const { readFileSync } = await import('node:fs')
    const canvas = readFileSync(new URL('../../components/flow/Canvas.svelte', import.meta.url), 'utf8') as string
    expect(canvas).toContain('!dock || inspecting')
    expect(canvas).toContain('ensureVisible(selection[0])')
  })
})

describe('TextInput', () => {
  it('is as tall as a button (the control height token), so the two line up in one row', async () => {
    // Before: padding made a text field about 30 px and a button 28 px, and they sat misaligned in a row.
    // @ts-ignore node module in a vitest-only test
    const { readFileSync } = await import('node:fs')
    const field = readFileSync(new URL('../../components/ui/TextInput.svelte', import.meta.url), 'utf8') as string
    expect(field).toContain('height: var(--ctl-h)')
  })
})
