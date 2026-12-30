import { describe, expect, it } from 'vitest'
import { callText, openCall, canReorder, commandFor, dropTarget, firstToShow, filterGroups, footerLine, groupState, headline, resultText, runnableRow, wholeNumber, type RunnerGroup, type RunnerRow, type RunWindow } from './runner'

const row = (id: string, name: string, on = true): RunnerRow => ({ id, node: id, name, verb: 'GET', on, pos: 0, warn: '', write: false, result: null })
const group = (name: string, steps: RunnerRow[]): RunnerGroup => ({ name, first: steps[0].id, ticked: steps.filter((s) => s.on).length, steps })

const window = (over: Partial<RunWindow> = {}): RunWindow =>
  ({
    scope: 'collection', phase: 'setup', method: 'here', canMove: true, groups: [], ticked: 2, total: 2, env: 'staging', collectionName: 'Shop', inputs: [],
    kept: { saved: false, name: '', path: '', node: '', own: false, dirty: false }, summary: '2 steps · staging', action: { kind: 'start', label: 'Start run', enabled: true, reason: '' },
    ...over,
  }) as RunWindow

describe('runnableRow', () => {
  // Before: only a flow had a Run entry, so a folder or a collection could not be run as a whole.
  it('offers a collection, a folder of requests, a request and a flow', () => {
    expect(runnableRow({ kind: 'collection' })).toBe(true)
    expect(runnableRow({ kind: 'folder', tree: 'requests' })).toBe(true)
    expect(runnableRow({ kind: 'request' })).toBe(true)
    expect(runnableRow({ kind: 'flow' })).toBe(true)
  })

  it('does not offer a folder of flows, an environment or nothing', () => {
    expect(runnableRow({ kind: 'folder', tree: 'flows' })).toBe(false)
    expect(runnableRow({ kind: 'environment' })).toBe(false)
    expect(runnableRow(undefined)).toBe(false)
  })
})

describe('groups', () => {
  const groups = [group('orders', [row('a', 'Create order'), row('b', 'Get order', false)]), group('pay', [row('c', 'Charge')])]

  it('says whether all, some or none of a group is ticked', () => {
    expect([groupState(groups[0]), groupState(groups[1]), groupState(group('x', [row('d', 'D', false)]))]).toEqual(['some', 'all', 'none'])
  })

  // Before: the mockup's filter hid rows but left their empty folders.
  it('filters by name without regard to case and drops a group with no step left', () => {
    const got = filterGroups(groups, 'ORDER')

    expect(got.map((g) => g.name)).toEqual(['orders'])
    expect(got[0].steps.map((s) => s.id)).toEqual(['a', 'b'])
  })

  it('keeps the groups as they are when the filter is empty', () => {
    expect(filterGroups(groups, '  ')).toBe(groups)
  })
})

describe('reordering', () => {
  it('is allowed only before a run, on a list that can move, and not while filtered', () => {
    expect(canReorder(window(), '')).toBe(true)
    expect(canReorder(window(), 'ord')).toBe(false)
    expect(canReorder(window({ canMove: false }), '')).toBe(false)
    expect(canReorder(window({ phase: 'running' }), '')).toBe(false)
  })

  it('treats a drop on itself as no move', () => {
    expect(dropTarget('a', 'a')).toBeNull()
    expect(dropTarget('a', 'b')).toBe('b')
  })
})

describe('results', () => {
  it('words a step that ran more than once with its passes and time', () => {
    const r = { state: 'failed', millis: 1500, passed: 2, failed: 1, problem: '', code: '', lane: '', calls: 3, was: '' } as const

    expect(resultText(r)).toBe('2 of 3 passed · 1.5 s')
    expect(resultText({ ...r, state: 'skipped' })).toBe('not run')
  })

  it('heads a result by what failed, what passed, or that it was stopped', () => {
    const base = { status: 'passed', done: 2, total: 2, passed: 2, failed: 0, skipped: 0, millis: 0, problem: '', saved: [], rounds: 1, stopped: '', compared: '' }

    expect(headline(base)).toBe('All passed')
    expect(headline({ ...base, status: 'failed', failed: 2 })).toBe('2 steps failed')
    expect(headline({ ...base, status: 'cancelled' })).toBe('Stopped')
  })
})

describe('the footer and the command', () => {
  // Before: a disabled button said nothing about why.
  it('says why the main button cannot be pressed, else what it does', () => {
    expect(footerLine(window())).toBe('2 steps · staging')
    expect(footerLine(window({ action: { kind: 'schedule', label: 'Schedule run', enabled: false, reason: 'Keep it as a flow first.' } }))).toBe('Keep it as a flow first.')
  })

  it('gives the flowi run command of the kept flow with the environment and the inputs given', () => {
    const v = window({ kept: { saved: true, name: 'Orders', path: 'orders-smoke', node: '', own: false, dirty: false }, inputs: [{ name: 'user', value: 'ann', required: true }, { name: 'skip', value: '', required: false }] })

    expect(commandFor(v)).toBe('flowi run orders-smoke --collection Shop --env staging --input user=ann')
    expect(commandFor(window())).toBe('')
  })
})

describe('wholeNumber', () => {
  it('reads a typed number within its limits, else keeps the old one', () => {
    expect(wholeNumber('12', 1, 999, 1)).toBe(12)
    expect(wholeNumber('5000', 1, 999, 1)).toBe(999)
    expect(wholeNumber('-4', 0, 10, 3)).toBe(0)
    expect(wholeNumber('', 1, 999, 7)).toBe(7)
    expect(wholeNumber('abc', 1, 999, 7)).toBe(7)
  })
})

describe('the calls of a step', () => {
  const call = (index: number, state: string, code = '', millis = 0, tries = 1) => ({ index, label: `Time ${index + 1}`, state, millis, code, problem: '', tries, sent: true })
  const row = (id: string, state: string, calls: number, on = true) => ({ id, name: id, verb: 'GET', on, pos: 1, warn: '', write: false, result: { state, millis: 1, passed: 1, failed: 0, problem: '', code: '', lane: '', calls } })
  const window = (steps: ReturnType<typeof row>[]) => ({ groups: [{ name: '', first: steps[0].id, ticked: steps.length, steps }] }) as unknown as RunWindow

  const seq = (step: string, index: number, state: string) => ({ ...call(index, state), seq: 0, step, name: step, verb: 'GET', round: '' })

  it('opens the call that was picked, else the first call of the step that failed, else its last', () => {
    const rows = [seq('a', 0, 'passed'), seq('b', 0, 'passed'), seq('a', 1, 'failed'), seq('b', 1, 'passed')]
    expect(openCall(rows, 'a', -1)).toBe(rows[2])
    expect(openCall(rows, 'b', -1)).toBe(rows[3])
    expect(openCall(rows, 'a', 0)).toBe(rows[0])
    expect(openCall(rows, 'a', 5)).toBeUndefined()
    expect(openCall(rows, '', -1)).toBeUndefined()
    expect(openCall(rows, 'c', -1)).toBeUndefined()
  })

  it('words a call by its code, its tries and its time, leaving out what is not known', () => {
    expect(callText(call(0, 'passed', '200', 1500))).toBe('200 · 1.5 s')
    expect(callText(call(0, 'failed', '503', 20, 3))).toBe('503 · 3 tries · 20 ms')
    expect(callText(call(0, 'skipped'))).toBe('')
  })

  it('opens the step that failed after a run, and none when nothing failed', () => {
    expect(firstToShow(window([row('a', 'passed', 3), row('b', 'failed', 1), row('c', 'failed', 1)]))).toBe('b')
    expect(firstToShow(window([row('a', 'passed', 1), row('b', 'passed', 3)]))).toBe('')
  })
})
