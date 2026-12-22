// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import SchedulesScreen from '../../components/screens/SchedulesScreen.svelte'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { runPanelsOf } from '$lib/run/runpanels.svelte'
import type { ScheduleView, SchedulesView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Schedules screen over a fake Go: each row says how the newest run went, opens it, and runs the flow now.
// Before: a row said when the schedule fires and nothing about what happened, and had no way to run it.

const ago = (hours: number) => {
  const d = new Date(Date.now() - hours * 3_600_000)
  const two = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())} ${two(d.getHours())}:${two(d.getMinutes())}`
}

const schedule = (patch: Partial<ScheduleView> = {}): ScheduleView => ({
  name: 'nightly', flow: 'soak', collection: 'C1', cron: '0 3 * * *', env: 'staging', inputs: '', tz: '', disabled: false, onFailure: '', onSuccess: '',
  flowLabel: 'Shop › soak', skips: 0, when: 'Every day at 03:00', nextAt: '', fires: [], node: 'f:C1:F1', last: null, needs: [], needsEnv: '', needsNote: '', history: [], running: false, ...patch,
})
const failedLast = () => ({ status: 'failed', bad: true, run: 'R2', at: ago(9), took: '6 m 12 s', trigger: 'schedule nightly', env: 'staging' })

const view = (schedules: ScheduleView[]): SchedulesView => ({ runner: { state: 'stopped', notes: [], upcoming: [], triggerAddr: '', error: '' }, schedules, recent: [], flows: [], environments: [], triggerAddr: '', hasToken: false })

function show(schedules: ScheduleView[]) {
  fake.answer('SchedulesService.State', () => view(schedules))
  return render(SchedulesScreen)
}

// A schedule's line shows what it did and what can be done with it once it is opened.
const openLine = async (name = 'nightly') => fireEvent.click((await screen.findByText(name)).closest('button')!)

beforeEach(() => {
  fake.reset()
  app.tabs = []
  app.tree = { name: 'Demo', folder: '', roots: [{ id: 'f:C1:F1', kind: 'flow', label: 'soak' }], environments: ['staging'], envColours: {}, protected: [], selected: 'staging' }
  ui.dialog = null
})
afterEach(cleanup)

describe('Schedules: latest result and run now', () => {
  it('Given a failed last run When the screen opens Then the row says how it ended, when, how long and who started it', async () => {
    show([schedule({ last: failedLast() })])

    await openLine()
    expect(screen.getByText(/9 hours ago · 6 m 12 s · by schedule nightly/)).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Open the run' })).toBeTruthy()
  })

  it('Given a schedule that never ran Then the row says so and offers no run to open', async () => {
    show([schedule()])
    await openLine()

    await screen.findByText('No run yet in this environment')
    expect(screen.queryByRole('button', { name: 'Open the run' })).toBeNull()
  })

  it('Given the environment lacks values Then the row says the next run will fail and why', async () => {
    show([schedule({ needs: ['token (no value)', 'region (not defined)'] })])
    await openLine()

    await screen.findByText('Will fail in staging: token (no value) · region (not defined)')
  })

  it('Given a disabled schedule Then it does not claim a missing run or missing values', async () => {
    const { container } = show([schedule({ disabled: true, needs: ['token (no value)'] })])

    await openLine()
    expect(container.querySelector('.result')).toBeNull()
  })

  it('Given a failed run When Open the run is pressed Then the flow opens with that run in the run inspector', async () => {
    fake.answer('FlowService.Open', () => ({ node: 'f:C1:F1' }))
    fake.answer('WorkspaceService.NoteOpened', () => undefined)
    show([schedule({ last: failedLast() })])
    await openLine()

    await fireEvent.click(await screen.findByRole('button', { name: 'Open the run' }))

    await waitFor(() => expect(app.active).toBe('f:C1:F1'))
    expect(runPanelsOf('f:C1:F1').inspector).toBe('R2')
  })

  it('Given a schedule When Run now is pressed Then Go runs it and its flow opens to show the run', async () => {
    fake.answer('SchedulesService.RunNow', () => 'f:C1:F1')
    fake.answer('FlowService.Open', () => ({ node: 'f:C1:F1' }))
    fake.answer('WorkspaceService.NoteOpened', () => undefined)
    show([schedule()])
    await openLine()

    await fireEvent.click(await screen.findByRole('button', { name: 'Run now' }))

    await waitFor(() => expect(app.active).toBe('f:C1:F1'))
    expect(fake.called('SchedulesService.RunNow', 'nightly')).toBe(true)
  })

  it('Given a protected environment When Run now is pressed Then it asks first, naming the steps that change data, and runs only when confirmed', async () => {
    fake.answer('SchedulesService.RunNow', () => 'f:C1:F1')
    fake.answer('FlowService.Open', () => ({ node: 'f:C1:F1' }))
    fake.answer('FlowService.Writes', () => ['pay: POST orders/pay'])
    fake.answer('WorkspaceService.NoteOpened', () => undefined)
    app.tree = { ...app.tree!, protected: ['staging'] }
    show([schedule()])
    await openLine()

    await fireEvent.click(await screen.findByRole('button', { name: 'Run now' }))

    await waitFor(() => expect(ui.dialog?.kind).toBe('confirm'))
    expect(ui.dialog && 'text' in ui.dialog ? ui.dialog.text : '').toContain('pay: POST orders/pay')
    expect(fake.called('SchedulesService.RunNow')).toBe(false)
    if (ui.dialog?.kind === 'confirm') ui.dialog.done()
    await waitFor(() => expect(fake.called('SchedulesService.RunNow', 'nightly')).toBe(true))
  })

  it('Given a schedule whose flow is not found Then Run now is off', async () => {
    show([schedule({ node: '', flowLabel: '' })])
    await openLine()

    const run = await screen.findByRole('button', { name: 'Run now' })
    expect((run as HTMLButtonElement).disabled).toBe(true)
    expect(within(run.closest('.row') as HTMLElement).queryByText('No run yet in this environment')).toBeNull()
  })
})

describe('Schedules: the table', () => {
  it('Given a schedule that tells nobody When the screen opens Then the row says so, and a webhook name is shown without its address', async () => {
    // Before: whether a failure of a schedule would be heard by anyone was only in the edit form.
    show([schedule({ name: 'quiet', onFailure: '' }), schedule({ name: 'loud', onFailure: 'https://hooks.example/secret-path' }), schedule({ name: 'pager', onFailure: 'env:PAGER_URL' })])

    await screen.findByText('quiet')

    expect(screen.getAllByText('tells nobody')).toHaveLength(1)
    await openLine('pager')
    expect(screen.getByText('env:PAGER_URL')).toBeTruthy()
    expect(document.body.textContent).not.toContain('secret-path')
  })

  it('Given runs on a schedule When the screen opens Then the last 14 are drawn as one strip that says how they went', async () => {
    const history = [{ run: 'R1', status: 'passed', at: ago(30) }, { run: 'R2', status: 'failed', at: ago(9) }]
    show([schedule({ history })])

    const strip = await screen.findByRole('img', { name: 'Last 2 runs: 1 passed, 1 failed' })

    expect(strip.querySelectorAll('i').length).toBe(14)
  })
})

describe('Schedules: recent runs', () => {
  // Before: what had run lately was read one schedule at a time.
  it('Given runs of scheduled flows Then they are listed together and one opens in the run inspector', async () => {
    fake.answer('FlowService.Open', () => ({ node: 'f:C1:F1' }))
    fake.answer('WorkspaceService.NoteOpened', () => undefined)
    fake.answer('SchedulesService.State', () => ({ ...view([schedule()]), recent: [{ schedule: 'nightly', flow: 'Shop › soak', node: 'f:C1:F1', run: 'R9', status: 'failed', at: ago(2) }] }))
    render(SchedulesScreen)

    const recent = await screen.findByRole('group', { name: 'Recent runs of scheduled flows' })
    await fireEvent.click(within(recent).getByText('nightly').closest('button')!)
    await fireEvent.click(screen.getByRole('button', { name: 'Open run' }))

    await waitFor(() => expect(runPanelsOf('f:C1:F1').inspector).toBe('R9'))
  })
})
