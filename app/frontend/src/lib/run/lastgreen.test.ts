import { describe, expect, it } from 'vitest'
import { baselineIndex, lastGreenIndex, previousIndex } from './lastgreen'

// Go decides which statuses are failures and sends `failed` with each run; the tests spell the same words out.
const BAD = ['failed', 'error', 'aborted']
const entry = (status: string, counted?: boolean) => ({ status, failed: BAD.includes(status), counted })
const runs = (statuses: string[], counted: (boolean | undefined)[] = []) => statuses.map((s, i) => entry(s, counted[i]))

describe('the last green run', () => {
  it('should be the newest passed run when the latest one failed', () => {
    expect(lastGreenIndex(runs(['failed', 'failed', 'passed', 'failed', 'passed']))).toBe(2)
    expect(lastGreenIndex(runs(['error', 'passed']))).toBe(1)
    expect(lastGreenIndex(runs(['aborted', 'cancelled', 'passed']))).toBe(2)
  })

  it('should be nothing when the latest run passed, was cancelled, or no run ever passed', () => {
    expect(lastGreenIndex(runs(['passed', 'failed']))).toBe(-1)
    expect(lastGreenIndex(runs(['cancelled', 'passed']))).toBe(-1)
    expect(lastGreenIndex(runs(['failed', 'failed']))).toBe(-1)
    expect(lastGreenIndex(runs([]))).toBe(-1)
  })
})

describe('the last green run when some runs are parts of the flow', () => {
  it('should skip a part run that passed: it holds only the steps it ran', () => {
    // Before: re-running from a step and passing made that part run the "last green run" the next failure was
    // compared with, so the comparison showed every step it had left out as missing.
    const statuses = ['failed', 'passed', 'passed']

    expect(lastGreenIndex(runs(statuses, [true, false, true]))).toBe(2)
    expect(lastGreenIndex(runs(statuses))).toBe(1)
    expect(lastGreenIndex(runs(statuses, [true, undefined, true]))).toBe(1)
  })

  it('should read the failure from the run itself, not from its status word', () => {
    // Before: the status words were compared here; now Go's `failed` decides.
    const newest = { status: 'mystery', failed: true, counted: true }

    expect(lastGreenIndex([newest, entry('passed')])).toBe(1)
    expect(lastGreenIndex([{ ...newest, failed: false }, entry('passed')])).toBe(-1)
  })

  it('should be nothing when only part runs passed', () => {
    expect(lastGreenIndex(runs(['failed', 'passed'], [true, false]))).toBe(-1)
  })
})

describe('the baseline of any run in the history', () => {
  const history = [
    entry('failed', true),
    entry('passed', false),
    entry('failed', true),
    entry('passed', true),
    entry('passed', true),
  ]

  it('should be the last full run that passed before it, as an index into the history', () => {
    expect(baselineIndex(history, 0)).toBe(3)
    expect(baselineIndex(history, 2)).toBe(3)
  })

  it('should be nothing for a run that passed, one that is not there, or a failure with no green run before it', () => {
    expect(baselineIndex(history, 3)).toBe(-1)
    expect(baselineIndex(history, 9)).toBe(-1)
    expect(baselineIndex(history, -1)).toBe(-1)
    expect(baselineIndex([entry('failed'), entry('failed')], 0)).toBe(-1)
  })
})

describe('the previous run', () => {
  const run = (status: string, counted = true) => entry(status, counted)

  it('should be the next older run of the flow itself, whatever its status', () => {
    expect(previousIndex([run('failed'), run('failed'), run('passed')], 0)).toBe(1)
    expect(previousIndex([run('passed'), run('failed')], 0)).toBe(1)
  })

  it('should skip a part of the flow, which holds only the steps it ran', () => {
    expect(previousIndex([run('failed'), run('passed', false), run('passed')], 0)).toBe(2)
    expect(previousIndex([run('failed'), run('passed', false)], 0)).toBe(-1)
  })

  it('should count from the run asked about, not the newest, and be nothing for the oldest or an unknown run', () => {
    expect(previousIndex([run('failed'), run('passed'), run('failed')], 1)).toBe(2)
    expect(previousIndex([run('failed')], 0)).toBe(-1)
    expect(previousIndex([run('failed')], 5)).toBe(-1)
    expect(previousIndex([run('failed')], -1)).toBe(-1)
  })
})
