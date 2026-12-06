import { describe, expect, it } from 'vitest'
import { markLook, resultRest, resultWord, scheduleStatus, stripPadding, stripSummary } from './schedulerow'

const now = Date.parse('2026-01-01T00:00:00Z')
const row = (over = {}) => ({ disabled: false, flowLabel: 'Shop › checkout', nextAt: '2026-01-01T03:00:00Z', ...over })

describe('scheduleStatus', () => {
  // Before: every row with a nextAt said "Next run in …", whether or not the runner was on or the flow existed.
  it('counts down when the runner is on and the flow exists', () => {
    expect(scheduleStatus(row(), true, now)).toEqual({ text: 'Next run in 3 h', firing: true })
  })
  it('says the schedules are paused when the runner is off', () => {
    expect(scheduleStatus(row(), false, now)).toEqual({ text: 'Paused: the schedules are not firing', firing: false })
  })
  it('says the flow is missing instead of counting down', () => {
    expect(scheduleStatus(row({ flowLabel: '' }), true, now).text).toMatch(/Flow not found/)
  })
  it('keeps Disabled first, and Never fires when no time exists', () => {
    expect(scheduleStatus(row({ disabled: true, flowLabel: '' }), false, now).text).toBe('Disabled')
    expect(scheduleStatus(row({ nextAt: '' }), true, now).text).toBe('Never fires')
  })
  it('says Due now once the time has passed, not "Next run " with nothing after it', () => {
    expect(scheduleStatus(row({ nextAt: '2025-12-31T23:00:00Z' }), true, now).text).toBe('Due now')
  })
})

describe('resultWord and resultRest', () => {
  // Before: the Schedules row said when a schedule fires and nothing about what its last run did.
  it('says how a run ended in plain words, one for each status', () => {
    expect(['passed', 'failed', 'error', 'aborted', 'cancelled'].map(resultWord)).toEqual(['Passed', 'Failed', 'Ended with an error', 'Did not finish', 'Cancelled'])
    expect(resultWord('mystery')).toBe('mystery')
  })
  it('says when, how long and who started it, leaving out what is not known', () => {
    const at = new Date(2026, 11, 5, 12, 0)
    expect(resultRest({ status: 'failed', at: '2026-12-05 03:00', took: '6 m 12 s', trigger: 'schedule nightly' }, at)).toBe('9 hours ago · 6 m 12 s · by schedule nightly')
    expect(resultRest({ status: 'passed', at: '2026-12-05 11:55', took: '', trigger: '' }, at)).toBe('5 minutes ago')
  })
})

describe('the strip of the last 14 runs', () => {
  // Before: a row said how the newest run went and nothing of the ones before it, so a flaky night looked like a one-off.
  it('says a run with no ending as "Did not finish" and one still going as "Running"', () => {
    expect(resultWord('unfinished')).toBe('Did not finish')
    expect(resultWord('running')).toBe('Running')
  })
  it('draws a failure, a run that never ended and a pass differently and a cancelled run quietly', () => {
    expect(['passed', 'failed', 'error', 'aborted', 'unfinished', 'running', 'cancelled', 'odd'].map(markLook)).toEqual(['ok', 'bad', 'bad', 'bad', 'bad', 'warn', 'muted', 'muted'])
  })
  it('sums the runs up in words for the strip label', () => {
    const marks = [{ status: 'passed' }, { status: 'passed' }, { status: 'failed' }, { status: 'unfinished' }, { status: 'aborted' }]

    expect(stripSummary(marks)).toBe('Last 5 runs: 2 passed, 1 failed, 2 did not finish')
    expect(stripSummary([{ status: 'passed' }])).toBe('Last 1 run: 1 passed')
    expect(stripSummary([])).toBe('No runs yet')
  })
  it('pads a short history on the left so the strip is as wide as a full one', () => {
    expect(stripPadding([1, 2, 3])).toHaveLength(11)
    expect(stripPadding(new Array(14))).toHaveLength(0)
    expect(stripPadding(new Array(20))).toHaveLength(0)
  })
})
