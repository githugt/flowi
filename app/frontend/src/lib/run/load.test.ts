import { describe, expect, it } from 'vitest'
import { addLimit, changeText, changeTone, chartLine, chartRows, csvExample, rowCount, stepLimit, durationText, leftText, loadDefaults, loadHeadline, loadRequest, lengthText, msText, sawText, shareText, whole } from './load'

// Before: the Run tab could run a list once; there was no load test to type numbers for.
describe('the load test form', () => {
  it('Given typed numbers Then they are kept to what the library takes', () => {
    expect(whole('50', 1, 200, 10)).toBe(50)
    expect(whole('', 1, 200, 10)).toBe(10)
    expect(whole('abc', 1, 200, 10)).toBe(10)
    expect(whole('5000', 1, 200, 10)).toBe(200)
    expect(whole('-4', 0, 100, 3)).toBe(0)
  })
  it('Given the form Then the request has whole numbers and one limit for each line', () => {
    const r = loadRequest({ ...loadDefaults, vus: '300', ramp: '5', hold: '0', limits: ' p95<1s \n\nerrors<1% ', confirm: ' prod ' })
    expect(r).toMatchObject({ vus: 200, rampSeconds: 5, holdSeconds: 1, thinkMillis: 500, thresholds: ['p95<1s', 'errors<1%'], confirmEnv: 'prod' })
  })
  it('Given a ramp and a hold Then the length is their sum in words', () => {
    expect(lengthText({ ramp: '10', hold: '30' })).toBe('40 s')
    expect(lengthText({ ramp: '30', hold: '95' })).toBe('2 min 5 s')
    expect(durationText(120)).toBe('2 min')
  })
})

describe('what a load test says', () => {
  it('Given times and shares Then they read short', () => {
    expect(msText(84.2)).toBe('84 ms')
    expect(msText(4.25)).toBe('4.3 ms')
    expect(msText(1400)).toBe('1.4 s')
    expect(msText(0)).toBe('–')
    expect(shareText(0)).toBe('0%')
    expect(shareText(0.004)).toBe('0.4%')
    expect(shareText(0.5)).toBe('50%')
    expect(sawText({ saw: 0.01, unit: 'share' })).toBe('1.0%')
    expect(sawText({ saw: 520, unit: 'ms' })).toBe('520 ms')
  })
  it('Given a change against the test before Then slower is bad and within two percent is the same', () => {
    expect(changeText({ hasBaseline: false, changePct: 0 })).toBe('')
    expect(changeText({ hasBaseline: true, changePct: 1.5 })).toBe('same')
    expect(changeText({ hasBaseline: true, changePct: 12.4 })).toBe('+12%')
    expect(changeText({ hasBaseline: true, changePct: -8 })).toBe('−8%')
    expect(changeTone({ hasBaseline: true, changePct: 12 })).toBe('fail')
    expect(changeTone({ hasBaseline: true, changePct: -12 })).toBe('ok')
    expect(changeTone({ hasBaseline: true, changePct: 0 })).toBe('')
  })
  it('Given a finished test Then the headline says how it ended', () => {
    const t = (passed: boolean) => ({ text: 'p95<1s', passed, saw: 1, unit: 'ms' })
    const base = { cancelled: false, passed: true, thresholds: [t(true)], turns: { count: 100, errors: 0 } }
    expect(loadHeadline({ problem: '', result: base } as never)).toBe('Every limit held.')
    expect(loadHeadline({ problem: '', result: { ...base, passed: false, thresholds: [t(true), t(false)] } } as never)).toBe('1 of 2 limits broken.')
    expect(loadHeadline({ problem: '', result: { ...base, passed: false, thresholds: [], turns: { count: 100, errors: 7 } } } as never)).toBe('7 of 100 turns failed.')
    expect(loadHeadline({ problem: '', result: { ...base, thresholds: [] } } as never)).toBe('No turn failed.')
    expect(loadHeadline({ problem: '', result: { ...base, cancelled: true } } as never)).toBe('Stopped before it ended.')
    expect(loadHeadline({ problem: 'no environment', result: null } as never)).toBe('no environment')
  })
  it('Given time passed Then what is left is said', () => {
    expect(leftText({ elapsed: 10, total: 40 })).toBe('30 s left')
    expect(leftText({ elapsed: 40, total: 40 })).toBe('')
  })
})

describe('the chart line', () => {
  it('Given a series Then the line runs from the left by time and is scaled to its largest value', () => {
    const series = [{ second: 0, v: 0 }, { second: 5, v: 50 }, { second: 10, v: 100 }]
    const line = chartLine(series, (p: { v: number }) => p.v, 10, 100, 40)
    expect(line.points).toBe('0.0,40.0 50.0,20.0 100.0,0.0')
    expect(line.max).toBe(100)
  })
  it('Given no points Then the line is empty', () => {
    expect(chartLine([], () => 0, 10, 100, 40).points).toBe('')
  })
})

describe('the chart rows', () => {
  // Before: one chart drew three lines each scaled to its own top, and a legend said "p95 time, up to 100 ms" without
  // saying that the 100 was only a floor for the scale; nobody could tell what the lines were measured against.
  it('Given a series Then each line says what it is, its value now and its highest, in words', () => {
    const series = [{ second: 1, p95: 40, perSecond: 4, vus: 2 }, { second: 2, p95: 58, perSecond: 18.4, vus: 5 }]
    const rows = chartRows(series, 10, 100, 40)
    expect(rows.map((r) => r.key)).toEqual(['p95', 'rate', 'users'])
    expect(rows[0]).toMatchObject({ now: '58 ms', peak: '58 ms' })
    expect(rows[1]).toMatchObject({ now: '18', peak: '18' })
    expect(rows[2]).toMatchObject({ now: '5', peak: '5' })
    expect(rows[0].about).toContain('95 of every 100')
  })
  it('Given no second measured yet Then nothing is claimed', () => {
    const rows = chartRows([], 10, 100, 40)
    expect(rows[0].now).toBe('–')
    expect(rows[2].now).toBe('0')
  })
})

describe('the limit and data helpers', () => {
  it('Given a step Then its limit is written with the step first', () => {
    expect(stepLimit('create')).toBe('create:p95<500ms')
    expect(stepLimit('create', 'p99<2s')).toBe('create:p99<2s')
  })
  it('Given a limit already in the box Then adding it again changes nothing', () => {
    expect(addLimit('p95<800ms', 'errors<1%')).toBe('p95<800ms\nerrors<1%')
    expect(addLimit('p95<800ms\nerrors<1%', 'errors<1%')).toBe('p95<800ms\nerrors<1%')
    expect(addLimit('', 'p95<500ms')).toBe('p95<500ms')
  })
  it('Given the flow inputs Then the example has a column for each and two rows', () => {
    expect(csvExample(['who', 'plan'])).toBe('who,plan\nwho_1,plan_1\nwho_2,plan_2')
    expect(csvExample([])).toBe('user\nuser_1\nuser_2')
  })
  it('Given CSV text Then the rows under the first line are counted', () => {
    expect(rowCount('who\nada\ngrace\n')).toBe(2)
    expect(rowCount('who')).toBe(0)
    expect(rowCount('')).toBe(0)
  })
})
