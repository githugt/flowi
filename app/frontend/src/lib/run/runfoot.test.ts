import { describe, expect, it } from 'vitest'
import { footLabel, footState, usualMs, type RunBar } from './runbars'
import card from '../../components/flow/StepCard.svelte?raw'

const bar = (ms: number, failed = false): RunBar => ({ status: failed ? 'failed' : 'passed', failed, ms, took: `${ms}ms` })

// Before: the card's bars were 9 units high on its bottom border, with no number and nothing said about a slow run.
describe('the foot of a step card', () => {
  it('Given three or more earlier passes Then the usual time is their median, else none', () => {
    expect(usualMs([bar(80), bar(100), bar(90), bar(300)])).toBe(90)
    expect(usualMs([bar(80), bar(100), bar(300)])).toBe(0)
    expect(usualMs([bar(80), bar(90), bar(100), bar(120), bar(1000)])).toBe(95)
  })
  it('Given failed earlier runs Then they are not part of what is usual', () => {
    expect(usualMs([bar(10, true), bar(80), bar(90), bar(100), bar(85)])).toBe(90)
  })
  it('Given the last run Then it is failed, slow (twice the usual and 50 ms more) or as usual', () => {
    const usual = [bar(80), bar(80), bar(80)]

    expect(footState([...usual, bar(400, true)])).toBe('failed')
    expect(footState([...usual, bar(210)])).toBe('slow')
    expect(footState([...usual, bar(150)])).toBe('ok')
    expect(footState([bar(10), bar(10), bar(10), bar(30)])).toBe('ok') // twice as long, but only 20 ms more
    expect(footState([])).toBe('none')
  })
  it('Given a slow run Then the words say how long it took against the usual', () => {
    expect(footLabel([bar(80), bar(80), bar(80), bar(210)])).toBe('The last 4 runs, oldest first: none failed. The last took 210ms, longer than the usual 80 ms')
  })
  it('Given the card Then it draws the foot with a dot, a rule, the bars, and a corner dot when zoomed out', () => {
    expect(card).toContain('class="footline"')
    expect(card).toContain('class="footdot {foot}"')
    expect(card).toContain('class="cornerdot {foot}"')
    expect(card).toContain('footRuns = $derived(runs.slice(-FOOT_BARS))')
  })
})
