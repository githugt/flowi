import { describe, expect, it } from 'vitest'
import { explainerParts, firstSentence, runTime } from './explainer'
import type { RunInspection } from './runinspect'

const inspection = (over: Partial<RunInspection>): RunInspection =>
  ({ runId: 'r1', baselineId: 'r0', steps: [], vars: [], produced: [], verdict: { headline: 'Failed at pay', tally: '', passed: 0, failed: 1, notRun: 0, failedSteps: ['pay'] }, ...over }) as RunInspection

describe('explainerParts', () => {
  // Before: the explanation of a failed run was in the footer's run inspector, away from the steps.
  it('Given a first difference and a baseline Then the first panel has one plain sentence', () => {
    const got = explainerParts(inspection({ first: { step: 'create', what: 'received', text: 'it got something else back', lines: [], failing: false } }), true)

    expect(got.first?.sentence).toBe('In create, it got something else back.')
    expect(got.failedSteps).toEqual(['pay'])
  })
  it('Given no earlier passing run Then there is no first panel, even if Go listed a difference', () => {
    const got = explainerParts(inspection({ first: { step: 'create', what: 'received', text: 'x', lines: [], failing: false } }), false)

    expect(got.first).toBeNull()
  })
  it('Given several failed steps Then all are listed for the person to pick from', () => {
    const got = explainerParts(inspection({ verdict: { headline: '', tally: '', passed: 0, failed: 2, notRun: 0, failedSteps: ['a', 'c'] } }), true)

    expect(got.failedSteps).toEqual(['a', 'c'])
  })
  it('keeps one full stop however Go ended the text', () => {
    expect(firstSentence('create', 'it sent less.')).toBe('In create, it sent less.')
  })
})

describe('runTime', () => {
  // Before: the line said "passed · 15:30:00 · 1.5s · 2 steps · staging", the Runs tab's whole label.
  it('gives the clock to the minute, and the day when it is not today', () => {
    expect(runTime({ day: 'Today', clock: '15:30:00', label: 'passed · 15:30:00' })).toBe('15:30')
    expect(runTime({ day: 'Mon 12 Jan', clock: '09:05:41', label: 'x' })).toBe('Mon 12 Jan 09:05')
  })
  it('falls back to the label when the row has no clock', () => {
    expect(runTime({ day: '', clock: '', label: 'passed' })).toBe('passed')
  })
})
