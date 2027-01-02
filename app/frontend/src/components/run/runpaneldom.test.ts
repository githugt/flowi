// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fuzzRun } from '$lib/run/fuzzrunstate.svelte'
import { load } from '$lib/run/loadstate.svelte'
import { fake } from '$lib/testing/fakewails'
import { FuzzRunView, LoadView, MatrixView, RunWindow, SequenceView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import FuzzRunPanel from './FuzzRunPanel.svelte'
import LoadPanel from './LoadPanel.svelte'
import MatrixResult from './MatrixResult.svelte'
import MatrixRunning from './MatrixRunning.svelte'
import RunBars from './RunBars.svelte'
import RunInCiDialog from './RunInCiDialog.svelte'
import RunTimeline from './RunTimeline.svelte'
import SequenceDiagram from './SequenceDiagram.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  load.view = null
  load.refused = ''
  fuzzRun.view = null
})
afterEach(cleanup)

const window_ = (over: object = {}) => new RunWindow({ env: 'dev', canMove: true, inputs: [{ name: 'user' }], groups: [{ steps: [{ id: '1', name: 'login', node: 'login', on: true }] }], ...over } as never)

describe('the load test of the Run tab', () => {
  // The panel holds the form; the Run button of the tab (RunnerScreen) starts it.
  it('adds the limit picked to the form, and shows the test going once started', async () => {
    fake.answer('RunnerService.StartLoad', () => new LoadView({ phase: 'running', env: 'dev', flow: 'checkout', vus: 5, elapsed: 2, total: 10 }))
    load.form.limits = ''
    render(LoadPanel, { view: window_() })

    await fireEvent.click(screen.getByRole('button', { name: /login/ }))
    expect(load.form.limits).toContain('login')
    await load.start()

    await waitFor(() => expect(screen.getByRole('progressbar', { name: 'Load test progress' })).toBeTruthy())
  })

  it('needs the environment named when it asks before writes, and says why a start was refused', async () => {
    fake.answer('RunnerService.StartLoad', () => Promise.reject(new Error('type prod to confirm')))
    render(LoadPanel, { view: window_({ env: 'prod', protected: true }) })
    expect(screen.getByRole('textbox', { name: 'Type prod to confirm' })).toBeTruthy()

    await load.start()

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('type prod to confirm'))
  })

  it('shows the limits met and the slowest steps of a finished test, and starts over', async () => {
    fake.answer('RunnerService.ForgetLoad', () => null)
    load.view = new LoadView({
      phase: 'finished',
      steps: [{ id: 'login', name: 'login', count: 10, errors: 1, p50: 12, p95: 40, p99: 90, max: 99, hasBaseline: false }],
      result: { turns: { count: 10, errors: 1, p50: 20, p95: 60, p99: 99 }, thresholds: [{ text: 'p95 < 50ms', passed: false, actual: '60ms' }], passed: false, series: [], steps: [], failures: [{ step: 'login', reason: 'answered 404 Not Found', count: 1 }] },
    } as never)
    render(LoadPanel, { view: window_() })

    expect(screen.getByText('p95 < 50ms')).toBeTruthy()
    // Before: failed turns had a share and no cause.
    expect(screen.getByRole('list', { name: 'Why turns failed' }).textContent).toContain('login: answered 404 Not Found')
    expect(screen.getByRole('rowheader', { name: 'login' })).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'New test' }))

    await waitFor(() => expect(fake.called('RunnerService.ForgetLoad')).toBe(true))
  })
})

describe('bad bodies for every ticked request', () => {
  it('lists what each request did with them, and the ones left out', () => {
    fuzzRun.view = new FuzzRunView({
      phase: 'finished', env: 'dev', count: 20, left: ['wait'],
      rows: [
        { node: 'a', name: 'login', state: 'done', result: { cases: 20, planned: 20, failed: 2, failures: [{ case: 'long name', why: 'the server answered 500' }], statuses: [], problem: '', ask: '' } },
        { node: 'b', name: 'health', state: 'done', result: { cases: 0, planned: 0, failed: 0, failures: [], statuses: [], problem: 'it has no body', ask: '' } },
      ],
    } as never)
    render(FuzzRunPanel, { view: window_() })

    expect(screen.getByText('the server answered 500')).toBeTruthy()
    expect(screen.getByText(/it has no body/)).toBeTruthy()
    expect(screen.getByText(/Left out, not requests: wait/)).toBeTruthy()
    expect(screen.getByRole('button', { name: 'New fuzz' })).toBeTruthy()
  })
})

describe('the parts that draw a finished run', () => {
  it('draws the matrix with a cell for each pair and why one failed', () => {
    const matrix = new MatrixView({
      dims: [{ name: 'user', values: ['ann', 'bo'] }, { name: 'plan', values: ['free'] }],
      cells: [{ labels: ['ann', 'free'], status: 'passed', why: '', detail: '' }, { labels: ['bo', 'free'], status: 'failed', why: 'status was 402', detail: '' }],
      passed: 1, total: 2,
    } as never)

    render(MatrixResult, { matrix })

    expect(screen.getByText('1 of 2 passed', { selector: 'p' })).toBeTruthy()
    expect(within(screen.getByRole('table')).getByRole('rowheader', { name: 'bo' })).toBeTruthy()
    expect(screen.getByText(/status was 402/)).toBeTruthy()
  })

  it('offers to stop a matrix that is running', async () => {
    const oncancel = vi.fn()
    render(MatrixRunning, { node: 'f:1', oncancel })

    await fireEvent.click(screen.getByRole('button', { name: /Cancel|Stop/ }))

    expect(oncancel).toHaveBeenCalled()
  })

  it('draws a bar per step and goes to the one clicked', async () => {
    const onselect = vi.fn()
    render(RunTimeline, { bars: [{ step: 'login', status: 'passed', startMs: 0, endMs: 30 }, { step: 'pay', status: 'failed', startMs: 30, endMs: 90 }], label: 'run 2', onselect })

    await fireEvent.click(screen.getByRole('button', { name: /pay/ }))

    expect(onselect).toHaveBeenCalledWith('pay')
  })

  it('opens the run of the history bar clicked', async () => {
    const onpick = vi.fn()
    render(RunBars, { bars: [{ status: 'passed', ms: 10, took: '10ms', failed: false }, { status: 'failed', ms: 40, took: '40ms', failed: true }], ids: ['r1', 'r2'], selected: 'r1', onpick } as never)

    await fireEvent.click(screen.getByRole('button', { name: 'Open the run that failed in 40ms' }))

    expect(onpick).toHaveBeenCalledWith('r2')
  })

  it('draws who called whom as a sequence', () => {
    const seq = new SequenceView({ title: 'checkout', hosts: ['api.test'], steps: [{ kind: 'call', host: 'api.test', text: 'POST /pay', failed: true }], mermaid: 'sequenceDiagram' } as never)

    const { container } = render(SequenceDiagram, { seq })

    expect(container.textContent).toContain('api.test')
    expect(container.textContent).toContain('POST /pay')
  })
})

describe('Run in CI', () => {
  it('shows the commands and both pipeline files for the chosen flows', async () => {
    fake.answer('CIService.Plan', () => ({ scope: 'checkout', commands: ['flowi run checkout --env ci'], junit: [], reportFiles: [], secrets: ['API_KEY'], github: 'on: push', gitlab: 'stages:' }))
    fake.answer('CIService.PlanTest', () => ({ command: 'flowi test --env ci', reports: 'flowi test --report out', github: 'on: push', gitlab: 'stages:', exits: [{ code: 1, meaning: 'a check failed' }] }))
    render(RunInCiDialog, { nodes: ['f:1'], env: 'ci', onclose: () => {} })

    await waitFor(() => expect(document.body.textContent).toContain('flowi test --env ci'))
    expect(document.body.textContent).toContain('a check failed')
    await fireEvent.click(screen.getByRole('radio', { name: 'flowi run (what is open)' }))

    expect(document.body.textContent).toContain('flowi run checkout --env ci')
    expect(document.body.textContent).toContain('API_KEY')
  })
})
