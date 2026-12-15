import { describe, expect, it } from 'vitest'
import { CANVAS_GESTURES, shortcutSheet } from '$lib/keys/shortcuts'
import { commandList } from '$lib/menu/commands'

describe('the shortcut sheet', () => {
  // Before: Ctrl+S, running a flow and the canvas keys (/, Ctrl+G, Ctrl+A/C/V, Ctrl+Z) were in no list.
  it('lists Save, Run flow and the canvas keys', () => {
    const sheet = shortcutSheet(false)
    expect(sheet).toContain('Ctrl+S')
    expect(sheet).toContain('run the flow')
    const gestures = CANVAS_GESTURES.join('\n')
    for (const key of ['/ ', 'Ctrl+G', 'Ctrl+A, Ctrl+C, Ctrl+V', 'Ctrl+Z']) expect(gestures).toContain(key)
  })
  it('offers Run flow in the palette when a flow is open', () => {
    const ctx = { environments: [], selected: '', themes: [], theme: '', canSend: false, canInspect: true, selectEnvironment: () => {}, setTheme: () => {} }
    expect(commandList(() => {}, ctx).some((c) => c.id === 'run-flow')).toBe(true)
    expect(commandList(() => {}, { ...ctx, canInspect: false }).some((c) => c.id === 'run-flow')).toBe(false)
  })
})
