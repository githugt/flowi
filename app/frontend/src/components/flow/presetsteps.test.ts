import { describe, expect, it } from 'vitest'
import editor from './FlowEditor.svelte?raw'

describe('Transform and Generate data in the step popup', () => {
  // Before: both were only reachable by adding a Set step and working out its row by hand.
  it('Given an entry that is a set step with a mode Then it is added with what it is for', () => {
    expect(editor).toContain("else if (s.type === 'set' && s.mode) FlowService.AddPresetStep(node, s.mode)")
  })
})
