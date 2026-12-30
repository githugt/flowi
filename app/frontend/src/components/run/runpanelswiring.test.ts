import { describe, expect, it } from 'vitest'
import approval from './ApprovalDialog.svelte?raw'
import fuzzPanel from './FuzzRunPanel.svelte?raw'
import loadPanel from './LoadPanel.svelte?raw'
import strip from './RunStrip.svelte?raw'

describe('the approve step in the window', () => {
  it('should hold the run until a person answers, and answer through the bridge', () => {
    // Before: ApprovalDialog had no test, so a dialog that could be dismissed with Escape would have let a run go on.
    expect(approval).toContain('alert')
    expect(approval).toContain('FlowService.AnswerApproval(id, yes)')
    expect(approval).toContain('answer(asking.id, false)')
    expect(approval).toContain('answer(asking.id, true)')
    expect(approval).not.toContain('onclose')
  })
})

describe('a load test or a fuzz run against a protected environment', () => {
  it('should ask for the environment name to be typed before it starts', () => {
    // Before: neither panel was covered; the check itself is Go's (a refusal comes back as `refused`), the panel must show it.
    for (const panel of [loadPanel, fuzzPanel]) {
      expect(panel).toContain('view.protected')
      expect(panel).toContain('Type ${view.env} to confirm')
      expect(panel).toContain('.refused')
      expect(panel).toContain('role="alert"')
    }
  })
})

describe('the strip of the last runs', () => {
  it('should say the pattern in words for a screen reader, not only in colours', () => {
    expect(strip).toContain('role="img"')
    expect(strip).toContain('aria-label={stripSummary(marks)}')
  })
})
