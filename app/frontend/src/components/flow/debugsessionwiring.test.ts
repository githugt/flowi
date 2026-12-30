import { describe, expect, it } from 'vitest'
import editor from './FlowEditor.svelte?raw'
import canvas from './Canvas.svelte?raw'
import card from './StepCard.svelte?raw'
import bar from './DebugBar.svelte?raw'

describe('a debug session in the window', () => {
  it('should mark the step it waits before on the canvas and bring it into view', () => {
    // Before: the paused step was only named in a bar, and could be off screen.
    expect(canvas).toContain('paused={card.paused}')
    expect(card).toContain('class:paused')
    expect(card).toContain('Paused here')
    expect(editor).toMatch(/const at = view\.debug\.paused\s+if \(at\) untrack\(\(\) => showStep\(at\)\)/)
  })

  it('should offer the outputs of the finished steps for change while paused', () => {
    // Before: SetDebugOutput existed but nothing in the window called it.
    expect(bar).toContain('FlowService.SetDebugOutput(node, step, key, value)')
    expect(bar).toContain('debug.outputs')
  })

  it('should show why a breakpoint was refused, and offer breakpoints outside Edit', () => {
    // Before: a refused ToggleBreak was dropped silently, and the menu item and toolbar needed Edit.
    expect(editor).toContain('FlowService.ToggleBreak(node, step).catch(ui.fail)')
    expect(bar).toContain('FlowService.ToggleBreak(node, id).catch(ui.fail)')
    const menu = editor.slice(editor.indexOf('function stepMenu'))
    const before = menu.slice(0, menu.indexOf('if (editing) {'))
    expect(before).toContain("label: 'Pause before this step'")
  })

  it('should offer retry for a step that failed, and a condition for each breakpoint', () => {
    // Before: a failed step ended the session, and a breakpoint paused every time.
    expect(bar).toContain('debug.failed')
    expect(bar).toContain("'Retry'")
    expect(bar).toContain('FlowService.SetBreakCondition(node, step, expr)')
    expect(bar).toContain('debug.conditions')
    expect(bar).toContain('debug.note')
  })

  it('should say which turn of a loop is waiting when the pause is inside one', () => {
    // Before: a breakpoint inside a loop or a branch was refused.
    expect(bar).toContain('{#if debug.pausedAt}')
  })
})
