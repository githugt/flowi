import { describe, expect, it } from 'vitest'
import { CLICK_SLOP, boxShown, dismissedFor, selectionKey, wasClick } from './stepbox'
import canvas from '../../components/flow/Canvas.svelte?raw'
// @ts-ignore
import gestures from './canvasgestures.svelte.ts?raw'
import editor from '../../components/flow/FlowEditor.svelte?raw'

// The box under a selected step (what it took in and gave out) and the click on the empty canvas that closes it.
// Before: that click, and Esc, cleared the selection, so the highlighted step, the run inspector and the side panel lost the step
// with the box; and a drag of the canvas, which starts with the same press, did the same.

describe('a click on the empty canvas, or a drag', () => {
  it('Given a press that ended where it began When it is judged Then it is a click', () => {
    expect(wasClick(100, 100, 100, 100)).toBe(true)
    expect(wasClick(100, 100, 102, 101)).toBe(true)
  })

  it('Given a press that travelled as far as a drag takes When it is judged Then it is a drag, which closes nothing', () => {
    expect(wasClick(100, 100, 100 + CLICK_SLOP, 100)).toBe(false)
    expect(wasClick(100, 100, 40, 160)).toBe(false)
  })
})

describe('whether the box of a step shows', () => {
  it('Given a selected step When nothing was let go of Then its box shows', () => {
    expect(boxShown(true, false, '', selectionKey(['list']))).toBe(true)
  })

  it('Given the box was let go of for this selection Then it is hidden, and the step is still the selected one', () => {
    const key = dismissedFor(['list'])

    expect(boxShown(true, false, key, selectionKey(['list']))).toBe(false)
  })

  it('Given the box was let go of When another step is selected Then its box shows again', () => {
    const key = dismissedFor(['list'])

    expect(boxShown(true, false, key, selectionKey(['create']))).toBe(true)
  })

  it('Given a pinned box When the canvas is clicked Then it stays', () => {
    const key = dismissedFor(['list'])

    expect(boxShown(true, true, key, selectionKey(['list']))).toBe(true)
    expect(boxShown(false, true, key, selectionKey(['create']))).toBe(true)
  })

  it('Given a step that is not selected Then it has no box unless it is pinned', () => {
    expect(boxShown(false, false, '', selectionKey(['list']))).toBe(false)
  })

  it('Given nothing is selected When the canvas is clicked Then nothing is remembered, so the next selection is never born hidden', () => {
    expect(dismissedFor([])).toBe('')
    expect(boxShown(true, false, dismissedFor([]), selectionKey(['list']))).toBe(true)
  })
})

describe('the canvas and the editor', () => {
  it('Given a click on the empty canvas Then it lets go of the box first, and of the selection when no box is left', () => {
    const background = canvas.slice(canvas.indexOf('function backgroundClicked'), canvas.indexOf('// The arrow picked by a click'))

    expect(background).toContain('if (closing) dismissedSel = dismissedFor(selection)')
    expect(background).toContain("else if (selection.length) onselect('', false)")
  })

  it('Given a press on the empty canvas Then it starts a pan and decides on release, by how far it went', () => {
    expect(gestures).toContain('dragging: true, background: true')
    expect(gestures).toContain("if (p?.kind === 'pan' && p.background && wasClick(p.sx, p.sy, e.clientX, e.clientY, DRAG_THRESHOLD)) this.#d.backgroundClicked()")
    // The pointer-down no longer closes anything, so panning the view cannot.
    const down = gestures.slice(gestures.indexOf('onbackground = '), gestures.indexOf('/** A press on a card'))
    expect(down).not.toContain('open = null')
    expect(down).not.toContain('dismissedSel')
  })

  it('Given the boxes Then a selected step shows its box unless it was let go of, and a pinned one always', () => {
    expect(canvas).toContain('boxShown(selectedUnits.has(u.id), pins.includes(u.nodes[0]), dismissedSel, nowKey)')
  })

  it('Given a click on a card Then its box shows again, and another selection resets what was let go of', () => {
    expect(canvas).toContain("dismissedSel = ''\n    onselect(u.nodes[0], false)")
    expect(canvas).toContain("dismissedSel = ''\n    if (!selection.includes(step)) onselect(step, false)")
    expect(canvas).toContain("if (dismissedSel && dismissedSel !== k) dismissedSel = ''")
  })

  it('Given Esc Then it closes the box when there is one, and the next Esc lets go of the selection', () => {
    expect(canvas).toContain('docked.some((u) => !pins.includes(u.nodes[0]))')
    const esc = canvas.slice(canvas.indexOf('// The next Esc, with no box left'), canvas.indexOf("if (ev.key === 'Escape') pickedEdge"))
    expect(esc.indexOf('dismissedSel = dismissedFor(selection)')).toBeGreaterThan(-1)
    expect(esc.indexOf('dismissedSel = dismissedFor(selection)')).toBeLessThan(esc.indexOf("onselect('', false)"))
  })

  it('Given the editor Then the canvas selection goes to Go as it is, and nothing dismisses the inspector', () => {
    expect(editor).toContain("const selectOnCanvas = (step: string, additive: boolean) => (additive ? FlowService.ToggleSelect(node, step) : FlowService.Select(node, step))")
    expect(editor).not.toContain('dismissDockStep')
    expect(editor).not.toContain('pickedUp')
  })
})
