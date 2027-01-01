import { describe, expect, it } from 'vitest'
import { markLook, resultRest, resultWord, runnerLabel, SCHEDULES_OFF_NOTICE, scheduleStatus, stripPadding, stripSummary } from './schedulerow'

const now = Date.parse('2026-01-01T00:00:00Z')
const row = (over = {}) => ({ disabled: false, flowLabel: 'Shop › checkout', nextAt: '2026-01-01T03:00:00Z', ...over })

describe('scheduleStatus', () => {
  // Before: every row with a nextAt said "Next run in …", whether or not the runner was on or the flow existed.
  it('counts down when the runner is on and the flow exists', () => {
    expect(scheduleStatus(row(), true, now)).toEqual({ text: 'Next run in 3 h', firing: true })
  })
  // Before: the row read "Paused: the schedules are not firing" in the failure colour as soon as a schedule was saved,
  // although off is the normal state when the app opens.
  it('says the schedules are off, as a fact and not as a fault, when the runner is off', () => {
    const status = scheduleStatus(row(), false, now)

    expect(status).toEqual({ text: 'Schedules are off', firing: false })
    expect(status.text).not.toMatch(/paused|not firing|error|fail/i)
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

describe('the switch and its notice', () => {
  // Before: the switch said "Stopped", which does not say what pressing it does, and the notice read as an error.
  it('names the switch by its state, so the label and the accessible name agree', () => {
    expect(runnerLabel('stopped')).toBe('Schedules off')
    expect(runnerLabel('running')).toBe('Schedules on')
    expect(runnerLabel('starting')).toBe('Starting…')
    expect(runnerLabel('stopping')).toBe('Stopping…')
    expect(runnerLabel('')).toBe('Schedules off')
  })
  it('tells what is true and what to do, in plain words', () => {
    expect(SCHEDULES_OFF_NOTICE).toBe('Schedules are off: nothing will run. Turned on, they run while this window is open.')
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
