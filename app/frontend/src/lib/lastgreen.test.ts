import { describe, expect, it } from 'vitest'
import { baselineIndex, lastGreenIndex, previousIndex } from './lastgreen'

describe('the last green run', () => {
  it('should be the newest passed run when the latest one failed', () => {
    expect(lastGreenIndex(['failed', 'failed', 'passed', 'failed', 'passed'])).toBe(2)
    expect(lastGreenIndex(['error', 'passed'])).toBe(1)
    expect(lastGreenIndex(['aborted', 'cancelled', 'passed'])).toBe(2)
  })

  it('should be nothing when the latest run passed, was cancelled, or no run ever passed', () => {
    expect(lastGreenIndex(['passed', 'failed'])).toBe(-1)
    expect(lastGreenIndex(['cancelled', 'passed'])).toBe(-1)
    expect(lastGreenIndex(['failed', 'failed'])).toBe(-1)
    expect(lastGreenIndex([])).toBe(-1)
  })
})

describe('the last green run when some runs are parts of the flow', () => {
  it('should skip a part run that passed: it holds only the steps it ran', () => {
    // Before: re-running from a step and passing made that part run the "last green run" the next failure was
    // compared with, so the comparison showed every step it had left out as missing.
    const statuses = ['failed', 'passed', 'passed']

    expect(lastGreenIndex(statuses, [true, false, true])).toBe(2)
    expect(lastGreenIndex(statuses)).toBe(1)
    expect(lastGreenIndex(statuses, [true, undefined, true])).toBe(1)
  })

  it('should be nothing when only part runs passed', () => {
    expect(lastGreenIndex(['failed', 'passed'], [true, false])).toBe(-1)
  })
})

describe('the baseline of any run in the history', () => {
  const history = [
    { status: 'failed', counted: true },
    { status: 'passed', counted: false },
    { status: 'failed', counted: true },
    { status: 'passed', counted: true },
    { status: 'passed', counted: true },
  ]

  it('should be the last full run that passed before it, as an index into the history', () => {
    expect(baselineIndex(history, 0)).toBe(3)
    expect(baselineIndex(history, 2)).toBe(3)
  })

  it('should be nothing for a run that passed, one that is not there, or a failure with no green run before it', () => {
    expect(baselineIndex(history, 3)).toBe(-1)
    expect(baselineIndex(history, 9)).toBe(-1)
    expect(baselineIndex(history, -1)).toBe(-1)
    expect(baselineIndex([{ status: 'failed' }, { status: 'failed' }], 0)).toBe(-1)
  })
})

describe('the previous run', () => {
  const run = (status: string, counted = true) => ({ status, counted })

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
