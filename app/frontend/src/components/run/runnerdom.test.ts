// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { runner } from '$lib/run/runnerstate.svelte'
import { fake } from '$lib/testing/fakewails'
import { RunWindow } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import RunnerScreen from '../screens/RunnerScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Run window over a fake Go: what it draws for each phase of a run, and what each press asks for.

const row = (id: string, pos: number, over: object = {}) => ({ id, name: id, verb: 'GET', on: true, pos, write: false, warn: '', result: null, ...over })
const result = (state: string, over: object = {}) => ({ state, millis: 12, passed: state === 'passed' ? 1 : 0, failed: state === 'failed' ? 1 : 0, problem: '', code: '', lane: '', calls: 1, since: 0, was: '', ...over })
const window = (over: object = {}) =>
  new RunWindow({
    rev: 1, runNo: 1, phase: 'setup', method: 'here', title: 'Shop', env: 'dev', envs: ['dev', 'prod'], fail: 'stop', iterations: 1, ticked: 2, total: 2,
    groups: [{ first: 'login', name: '', ticked: 2, steps: [row('login', 1, { verb: 'POST', write: true }), row('list', 2)] }],
    action: { kind: 'start', label: 'Start run', enabled: true, reason: '' },
    canMove: true,
    kept: { saved: false, own: false, dirty: false, name: 'Shop run', path: '' },
    schedule: { name: 'nightly', every: 'daily', days: [], at: '09:00', words: '', cron: '', error: '' },
    ...over,
  } as never)

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  app.tree = null
  fake.answer('RunnerService.Sequence', () => ({ run: 1, total: 0, rows: [] }))
})
afterEach(() => {
  cleanup()
  runner.forget()
})

function shown(view: RunWindow) {
  runner.view = view
  render(RunnerScreen)
}

describe('setting up a run', () => {
  it('lists the steps, and unticking one, choosing an environment and a failure rule ask Go', async () => {
    shown(window())

    await fireEvent.click(screen.getByRole('checkbox', { name: 'Include list' }))
    await fireEvent.change(screen.getByRole('combobox', { name: 'Environment' }), { target: { value: 'prod' } })
    await fireEvent.click(screen.getByRole('radio', { name: 'Keep going' }))

    expect(fake.callsTo('RunnerService.Toggle')).toEqual([['list']])
    expect(fake.callsTo('RunnerService.SetEnv')).toEqual([['prod']])
    expect(fake.callsTo('RunnerService.SetFail')).toEqual([['go']])
  })

  it('moves a step with the arrow keys on its handle', async () => {
    shown(window())

    await fireEvent.keyDown(screen.getByRole('button', { name: /^Move list/ }), { key: 'ArrowUp' })

    expect(fake.callsTo('RunnerService.Shift')).toEqual([['list', -1]])
  })

  it('saves the list as a flow under the name typed', async () => {
    shown(window())

    await fireEvent.input(screen.getByRole('textbox', { name: 'Flow name' }), { target: { value: 'Smoke' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Save as flow' }))

    expect(fake.callsTo('RunnerService.SaveAsFlow')).toEqual([['Smoke']])
  })

  // Before: Go said what a button had done and nothing drew it, so a saved schedule looked like a dead click.
  it('says what was scheduled and leads to Schedules', async () => {
    shown(window({ method: 'schedule', info: 'Scheduled “nightly”: every day at 09:00.' }))

    const opened = vi.spyOn(app, 'openScreen').mockImplementation(() => {})
    await fireEvent.click(screen.getByRole('button', { name: 'Open Schedules' }))

    expect(screen.getByText(/Scheduled “nightly”/)).toBeTruthy()
    expect(opened).toHaveBeenCalledWith('screen:schedules', 'Schedules')
  })

  it('shows the schedule fields and a refused time when the run is on a schedule', async () => {
    shown(window({ method: 'schedule', schedule: { name: 'nightly', every: 'weekly', days: [1], at: '9', words: '', cron: '', error: 'the time is HH:MM' } }))

    expect(screen.getByRole('alert').textContent).toContain('the time is HH:MM')
    await fireEvent.click(within(screen.getByRole('group', { name: 'Days' })).getAllByRole('button')[2]!)

    expect(fake.callsTo('RunnerService.SetSchedule')[0]).toEqual(['nightly', 'weekly', '9', [1, 2]])
  })

  it('shows the flow’s inputs and sends a changed one', async () => {
    shown(window({ inputs: [{ name: 'user', value: '', required: true }] }))

    const box = screen.getByRole('textbox', { name: 'Value of user' })
    await fireEvent.input(box, { target: { value: 'ada' } })
    await fireEvent.blur(box)

    expect(fake.callsTo('RunnerService.SetInput')).toEqual([['user', 'ada']])
  })

  it('warns of a value that is not set and offers the fix', async () => {
    shown(window({ warnings: [{ step: 'list', text: '{{token}} is read by list.', fix: 'Add login first' }] }))

    await fireEvent.click(screen.getByRole('button', { name: 'Add login first' }))

    expect(fake.callsTo('RunnerService.Fix')).toEqual([['list']])
  })

  it('looks for what a request needs when Suggestions is opened, and uses the answer', async () => {
    fake.answer('RunnerService.Suggest', () => ({ goal: 'list', goals: [{ path: 'list', name: 'list' }], note: '', done: false, needs: [{ path: 'login', name: 'login', role: 'gives token', verb: 'POST', in: false }], flows: [{ node: 'f1', name: 'Smoke', steps: 2 }] }))
    shown(window())

    await fireEvent.click(screen.getByRole('button', { name: /Suggestions/ }))
    await fireEvent.click(await screen.findByRole('button', { name: /^Use 1 step/ }))
    await fireEvent.click(screen.getByRole('button', { name: 'Run this flow' }))

    expect(fake.callsTo('RunnerService.UseSuggestion')).toEqual([['list']])
    expect(fake.callsTo('RunnerService.OpenFlow')).toEqual([['f1']])
  })

  it('asks before a run that changes data in a protected environment', async () => {
    fake.answer('RunnerService.Writes', () => ['POST login'])
    shown(window({ protected: true, writes: 1 }))

    await fireEvent.click(screen.getByRole('button', { name: 'Start run' }))

    await waitFor(() => expect(ui.dialog).toMatchObject({ title: 'Run on dev?' }))
    expect(fake.called('RunnerService.Start')).toBe(false)
  })

  it('shows a dry run of the list in a dialog', async () => {
    fake.answer('RunnerService.DryRun', () => ({ env: 'dev', rows: [{ id: 'list', name: 'list', verb: 'GET', method: 'GET', url: 'https://api.test/orders/{{id}}', headers: ['Accept: */*'], body: '', writes: false, notes: ['{{id}} is set by “login” when the run gets there.'], problem: '' }] }))
    shown(window())

    await fireEvent.click(screen.getByRole('button', { name: 'Dry run' }))

    const dialog = await screen.findByRole('dialog', { name: 'Dry run' })
    expect(within(dialog).getByText('GET https://api.test/orders/{{id}}')).toBeTruthy()
    expect(within(dialog).getByText(/is set by “login”/)).toBeTruthy()
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Close' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
  })

  it('shows the k6 script with what it cannot say, and saves it', async () => {
    fake.answer('RunnerService.K6', () => ({ file: 'shop.k6.js', script: 'export default function () {}', unsupported: ['a wait is left out'], envVars: ['base_url'] }))
    fake.answer('RunnerService.SaveK6', () => '/tmp/shop.k6.js')
    shown(window())

    await fireEvent.click(screen.getByRole('button', { name: 'k6 script' }))
    const dialog = await screen.findByRole('dialog', { name: 'k6 script' })
    expect(within(dialog).getByText('a wait is left out')).toBeTruthy()
    expect(within(dialog).getByText('base_url')).toBeTruthy()
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Save…' }))

    expect(await within(dialog).findByText('Saved to /tmp/shop.k6.js')).toBeTruthy()
    expect(fake.callsTo('RunnerService.SaveK6')).toEqual([['shop.k6.js', 'export default function () {}']])
  })
})

describe('a run under way and ended', () => {
  const steps = (a: object | null, b: object | null) => [{ first: 'login', name: '', ticked: 2, steps: [row('login', 1, { result: a }), row('list', 2, { result: b })] }]
  const counts = (over: object) => ({ status: 'passed', done: 2, total: 2, passed: 2, failed: 0, skipped: 0, millis: 40, since: 0, problem: '', saved: [], rounds: 1, stopped: '', compared: '', ...over })

  it('marks the step a stepped run waits at, and sends the next one, the rest, or stops', async () => {
    shown(window({ phase: 'running', stepping: true, held: 'list', heldText: 'Waiting before “list”', groups: steps(result('passed'), null), result: counts({ status: '', done: 1, passed: 1 }), action: { kind: 'next', label: 'Send next step', enabled: true, reason: '' } }))

    expect(screen.getByText('next')).toBeTruthy()
    expect(screen.getByText('Waiting before “list”')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Send next step' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Run the rest' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Stop' }))

    expect(['Next', 'RunRest', 'Cancel'].map((m) => fake.called(`RunnerService.${m}`))).toEqual([true, true, true])
  })

  it('tells how a run failed, what changed since the last, and runs only the failed steps again', async () => {
    shown(window({ phase: 'finished', groups: steps(result('passed'), result('failed', { problem: 'status was 500', code: 'FLW-RUN-001', was: 'was passed' })), result: counts({ status: 'failed', passed: 1, failed: 1, compared: 'Since the run before: 1 step now fails.' }), action: { kind: 'rerun', label: 'Run again', enabled: true, reason: '' } }))

    expect(screen.getByText('Since the run before: 1 step now fails.')).toBeTruthy()
    expect(screen.getByText('status was 500')).toBeTruthy()
    expect(screen.getByText('was passed')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Run failed again' }))

    expect(fake.callsTo('RunnerService.RerunFailed')).toEqual([[false]])
  })

  it('lists the calls in the order they happened and asks for the one pressed', async () => {
    fake.answer('RunnerService.Sequence', () => ({ run: 1, total: 1, rows: [{ seq: 1, step: 'list', index: 0, name: 'list', verb: 'GET', round: '', state: 'failed', http: 500, millis: 9 }] }))
    fake.answer('RunnerService.Call', () => ({ row: { problem: 'the server closed the connection' }, reason: '', note: '', response: null }))
    shown(window({ phase: 'finished', groups: steps(result('passed'), result('failed')), result: counts({ status: 'failed', passed: 1, failed: 1 }), action: { kind: 'rerun', label: 'Run again', enabled: true, reason: '' } }))

    expect(await screen.findByText(/In the order it happened · 1 request/)).toBeTruthy()

    expect((await screen.findByRole('group', { name: 'What list sent and got' })).textContent).toContain('the server closed the connection')
    expect(fake.callsTo('RunnerService.Call')).toEqual([['list', 0]])
  })

  it('offers New run and no rerun when every step passed', async () => {
    shown(window({ phase: 'finished', groups: steps(result('passed'), result('passed')), result: counts({}), action: { kind: 'rerun', label: 'Run again', enabled: true, reason: '' } }))

    expect(screen.queryByRole('button', { name: 'Run failed again' })).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: 'New run' }))

    expect(fake.called('RunnerService.Back')).toBe(true)
  })
})
