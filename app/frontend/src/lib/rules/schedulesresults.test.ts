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
  name: 'nightly', flow: 'soak', notebook: '', collection: 'C1', cron: '0 3 * * *', env: 'staging', inputs: '', tz: '', disabled: false, onFailure: '', onSuccess: '',
  flowLabel: 'Shop › soak', skips: 0, when: 'Every day at 03:00', nextAt: '', fires: [], node: 'f:C1:F1', last: null, needs: [], needsEnv: '', needsNote: '', history: [], running: false, past: [], ahead: [], laneNote: '', ...patch,
})
const failedLast = () => ({ status: 'failed', bad: true, run: 'R2', at: ago(9), took: '6 m 12 s', trigger: 'schedule nightly', env: 'staging', note: '' })

const view = (schedules: ScheduleView[]): SchedulesView => ({ runner: { state: 'stopped', notes: [], upcoming: [], triggerAddr: '', error: '' }, schedules, recent: [], flows: [], notebooks: [], destinations: [], tokens: [], calls: [], environments: [], defaultEnv: '', triggerAddr: '', hasToken: false, hours: ['00:00'], nowAt: 0.375, passRate: -1, attention: 0, nextName: '', nextIn: '' })
const running = (v: SchedulesView): SchedulesView => ({ ...v, runner: { ...v.runner, state: 'running' } })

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

describe('Schedules: the timeline', () => {
  it('Given a schedule that tells nobody When the screen opens Then the row says so, and a webhook name is shown without its address', async () => {
    // Before: whether a failure of a schedule would be heard by anyone was only in the edit form.
    show([schedule({ name: 'quiet', onFailure: '' }), schedule({ name: 'loud', onFailure: 'https://hooks.example/secret-path' }), schedule({ name: 'pager', onFailure: 'env:PAGER_URL' })])

    await screen.findByText('quiet')

    expect(screen.getAllByRole('button', { name: /tells nobody/ })).toHaveLength(1)
    await openLine('pager')
    expect(screen.getAllByText('env:PAGER_URL').length).toBeGreaterThan(0)
    expect(document.body.textContent).not.toContain('secret-path')
  })

  it('Given a schedule that tells nobody When add is pressed Then its form opens', async () => {
    show([schedule({ name: 'quiet' })])

    await fireEvent.click(await screen.findByRole('button', { name: /tells nobody/ }))

    expect(screen.getByRole('heading', { name: 'Edit quiet' })).toBeTruthy()
  })

  it('Given runs and firings When the screen opens Then each lane draws them where they sit', async () => {
    // Before: what had run and what was to come were two separate lists under the schedules.
    const past = [{ at: 0.1, status: 'passed' }, { at: 0.2, status: 'failed' }]
    fake.answer('SchedulesService.State', () => running(view([schedule({ past, ahead: [{ at: 0.5, status: '' }] })])))
    const { container } = render(SchedulesScreen)

    await screen.findByRole('img', { name: 'nightly: 2 runs lately, 1 ahead' })

    expect([...container.querySelectorAll<HTMLElement>('.lane i')].map((i) => [i.className.split(' ')[0], i.style.left])).toEqual([['past', '10%'], ['past', '20%'], ['next', '50%']])
    expect((container.querySelector('.lane .now') as HTMLElement).style.left).toBe('37.5%')
  })

  it('Given schedules are off When the screen opens Then it counts down to nothing and offers to turn them on', async () => {
    // Before: it showed "44 m until next run" and marks ahead although nothing would run.
    fake.answer('SchedulesService.State', () => ({ ...view([schedule({ ahead: [{ at: 0.5, status: '' }] })]), nextName: 'smoke', nextIn: '44 m' }))
    const { container } = render(SchedulesScreen)

    await screen.findByRole('button', { name: 'Turn on' })

    expect(screen.queryByText('44 m')).toBeNull()
    expect(screen.getByText('nothing will run')).toBeTruthy()
    expect(container.querySelectorAll('.lane i.next')).toHaveLength(0)
  })

  it('Given the figures from Go When the screen opens Then they stand over the lanes', async () => {
    fake.answer('SchedulesService.State', () => running({ ...view([schedule()]), passRate: 62, attention: 2, nextName: 'smoke', nextIn: '44 m' }))
    render(SchedulesScreen)

    expect(await screen.findByText('62%')).toBeTruthy()
    expect(screen.getByText('need attention')).toBeTruthy()
    expect(screen.getByText('44 m')).toBeTruthy()
    expect(screen.getByText('smoke')).toBeTruthy()
  })
})

describe('Schedules: recent runs', () => {
  it('Given runs of a schedule When it is opened Then they are listed and one opens in the run inspector', async () => {
    fake.answer('FlowService.Open', () => ({ node: 'f:C1:F1' }))
    fake.answer('WorkspaceService.NoteOpened', () => undefined)
    fake.answer('SchedulesService.State', () => ({ ...view([schedule()]), recent: [{ schedule: 'nightly', flow: 'Shop › soak', node: 'f:C1:F1', run: 'R9', status: 'failed', at: ago(2) }] }))
    render(SchedulesScreen)
    await openLine()

    const recent = await screen.findByRole('group', { name: 'Recent runs of nightly' })
    await fireEvent.click(within(recent).getByRole('button', { name: 'Open run' }))

    await waitFor(() => expect(runPanelsOf('f:C1:F1').inspector).toBe('R9'))
  })
})

describe('Schedules: what needs a token', () => {
  // Before: one card held "flowi serve runs schedules" and the token button, as if the command line needed a token.
  it('Given the screen When it opens Then the token is offered only for starting flows from other programs', async () => {
    show([schedule()])

    const others = (await screen.findByText('External triggers')).closest('.card') as HTMLElement
    const unattended = screen.getByText('Command line').closest('.card') as HTMLElement

    expect(within(others).getByRole('button', { name: 'New token' })).toBeTruthy()
    expect(within(unattended).queryByRole('button')).toBeNull()
    expect(unattended.textContent).toContain('No token needed')
  })
})

describe('Schedules: who is told', () => {
  const withDestinations = (s: ScheduleView): SchedulesView => ({ ...view([s]), destinations: [{ collection: 'C1', name: 'team-chat', kind: 'Slack' }, { collection: 'C2', name: 'elsewhere', kind: 'Teams' }] })
  const edit = async (s: ScheduleView) => {
    fake.answer('SchedulesService.State', () => withDestinations(s))
    render(SchedulesScreen)
    await openLine()
    await fireEvent.click(await screen.findByRole('button', { name: 'Edit' }))
    return screen.getByRole('combobox', { name: /Tell when a run fails/ }) as HTMLSelectElement
  }
  const options = (select: HTMLSelectElement) => [...select.options].map((o) => o.textContent)

  // Before: two text boxes asked for a webhook address or env:NAME, though destinations were already set up elsewhere.
  it('Given a schedule When it is edited Then the destinations of its collection are offered', async () => {
    const select = await edit(schedule({ onFailure: 'team-chat' }))

    expect(options(select)).toEqual(['Nobody', 'team-chat · Slack'])
    expect(select.value).toBe('team-chat')
  })

  // Before: a schedule added from the command line names its collection, and its form offered no flow and no destination.
  it('Given a schedule that names its collection When it is edited Then its flow is chosen and its destinations offered', async () => {
    fake.answer('SchedulesService.State', () => ({ ...withDestinations(schedule({ collection: 'Shop', onFailure: 'team-chat' })), flows: [{ label: 'Shop › soak', collection: 'C1', flow: 'F1' }] }))
    render(SchedulesScreen)
    await openLine()

    await fireEvent.click(await screen.findByRole('button', { name: 'Edit' }))

    expect((screen.getByRole('combobox', { name: /^Flow/ }) as HTMLSelectElement).value).toBe('C1/F1')
    expect(options(screen.getByRole('combobox', { name: /Tell when a run fails/ }) as HTMLSelectElement)).toEqual(['Nobody', 'team-chat · Slack'])
  })

  it('Given a schedule saved with an address When it is edited Then the address is kept and not shown', async () => {
    const select = await edit(schedule({ onFailure: 'https://hooks.example/secret-path' }))

    expect(options(select)).toEqual(['Nobody', 'team-chat · Slack', 'A webhook address (kept)'])
    expect(select.value).toBe('https://hooks.example/secret-path')
  })
})

describe('Schedules: the curl line', () => {
  // Before: the line always named the first flow, and a notebook could not be called at all.
  it('Given a token When a notebook is chosen Then the curl line runs that notebook', async () => {
    fake.answer('SchedulesService.State', () => ({ ...view([]), flows: [{ label: 'Shop › soak', collection: 'C1', flow: 'soak' }], notebooks: [{ label: 'Shop › guides/call-login', collection: 'C1', notebook: 'guides/call-login' }] }))
    fake.answer('SchedulesService.NewToken', () => 'tok-123')
    render(SchedulesScreen)
    await fireEvent.click(await screen.findByRole('button', { name: 'New token' }))
    await fireEvent.input(screen.getByRole('textbox', { name: 'Token name' }), { target: { value: 'ci' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Make' }))
    const choose = await screen.findByRole('combobox', { name: /The curl line runs/ })
    await screen.findByText(/\/flows\/soak\/run/)

    await fireEvent.change(choose, { target: { value: '1' } })

    expect(screen.getByText(/\/notebooks\/guides%2Fcall-login\/run/)).toBeTruthy()
  })
})

describe('Schedules: named trigger tokens', () => {
  const tokens = [{ name: 'ci', disabled: false, note: '', lastUsed: '2 h ago' }, { name: 'deploy-hook', disabled: true, note: 'only smoke/*', lastUsed: '' }]
  const calls = [{ ago: '2 h ago', token: 'ci', target: 'flow Shop › soak', refused: '' }, { ago: '3 h ago', token: 'deploy-hook', target: 'notebook first-login', refused: 'this token is disabled' }]
  const open = async () => {
    fake.answer('SchedulesService.State', () => ({ ...view([]), tokens, calls, hasToken: true }))
    render(SchedulesScreen)
    return await screen.findByRole('list', { name: 'Tokens' })
  }

  // Before: there was one unnamed token, so no caller could be told from another or turned off alone.
  it('Given two tokens When one is switched off Then only that one is disabled', async () => {
    fake.answer('SchedulesService.SetTokenDisabled', () => '')
    const list = await open()

    await fireEvent.click(within(list).getByRole('switch', { name: 'ci enabled' }))

    await waitFor(() => expect(fake.called('SchedulesService.SetTokenDisabled', 'ci', true)).toBe(true))
    expect(within(list).getByText('no calls yet · only smoke/*')).toBeTruthy()
  })

  it('Given calls When the screen opens Then each says which token made it and why one was refused', async () => {
    await open()

    const recent = screen.getByRole('group', { name: 'Recent calls' })

    expect(recent.textContent).toContain('flow Shop › soak')
    expect(recent.textContent).toContain('refused: this token is disabled')
  })

  // Before: a call made while the screen was open was not listed until the screen was opened again.
  it('Given tokens When half a minute passes Then the calls are read again', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    try {
      await open()
      const reads = () => fake.callsTo('SchedulesService.State').length
      const before = reads()

      await vi.advanceTimersByTimeAsync(30_000)

      expect(reads()).toBeGreaterThan(before)
    } finally {
      vi.useRealTimers()
    }
  })

  it('Given a token When it is removed Then it asks first', async () => {
    fake.answer('SchedulesService.RemoveToken', () => '')
    const list = await open()

    await fireEvent.click(within(list).getByRole('button', { name: 'Remove ci' }))

    expect(fake.called('SchedulesService.RemoveToken')).toBe(false)
    if (ui.dialog?.kind === 'confirm') ui.dialog.done()
    await waitFor(() => expect(fake.called('SchedulesService.RemoveToken', 'ci')).toBe(true))
  })
})

describe('Schedules: a notebook on a schedule', () => {
  const books = [{ label: 'Shop › guides/morning', collection: 'C1', notebook: 'guides/morning' }]
  const noted = (patch: Partial<ScheduleView> = {}) => schedule({ flow: '', notebook: 'guides/morning', flowLabel: 'Shop › guides/morning', node: 'notebook:C1/guides/morning', ...patch })

  // Before: the form offered flows only, so a notebook could not be run on a timer.
  it('Given a new schedule When a notebook is picked and saved Then Go is given the notebook and no flow or inputs', async () => {
    fake.answer('SchedulesService.State', () => ({ ...view([]), flows: [{ label: 'Shop › soak', collection: 'C1', flow: 'F1' }], notebooks: books }))
    fake.answer('SchedulesService.PreviewCron', () => ({ words: '', next: [], error: '' }))
    fake.answer('SchedulesService.Save', () => '')
    render(SchedulesScreen)
    await fireEvent.click(await screen.findByRole('button', { name: 'New schedule' }))
    await fireEvent.input(screen.getByRole('textbox', { name: /^Name/ }), { target: { value: 'morning' } })

    await fireEvent.change(screen.getByRole('combobox', { name: /^Flow or notebook/ }), { target: { value: 'notebook:C1/guides/morning' } })

    expect(screen.queryByRole('textbox', { name: /^Inputs/ })).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(fake.callsTo('SchedulesService.Save')).toHaveLength(1))
    expect(fake.callsTo('SchedulesService.Save')[0][1]).toMatchObject({ name: 'morning', notebook: 'guides/morning', flow: '', collection: 'C1', inputs: '' })
  })

  it('Given its last run failed Then the row says what did not pass and offers the notebook, not a run to inspect', async () => {
    show([noted({ last: { ...failedLast(), note: 'block 1: 500 Internal Server Error' } })])
    await openLine()

    screen.getByText('block 1: 500 Internal Server Error')
    expect(screen.queryByRole('button', { name: 'Open the run' })).toBeNull()

    await fireEvent.click(screen.getByRole('button', { name: 'Open the notebook' }))

    expect(app.active).toBe('notebook:C1/guides/morning')
  })

  it('Given a notebook schedule When Run now is pressed Then Go runs it and the screen stays', async () => {
    fake.answer('SchedulesService.RunNow', () => '')
    show([noted()])
    await openLine()

    await fireEvent.click(screen.getByRole('button', { name: 'Run now' }))

    await waitFor(() => expect(fake.callsTo('SchedulesService.RunNow')).toEqual([['nightly']]))
    expect(app.tabs).toHaveLength(0)
  })
})

// Before: a new schedule started on "default", which often was no environment, and was switched on by turning off a
// switch called Disabled.
describe('a new schedule', () => {
  it('Given an environment in use When New schedule is pressed Then it starts on it and reads as enabled', async () => {
    fake.answer('SchedulesService.State', () => ({ ...view([]), environments: ['staging'] }))
    render(SchedulesScreen)

    await fireEvent.click(await screen.findByRole('button', { name: /New schedule/ }))

    const env = (await screen.findByLabelText('Environment')) as HTMLSelectElement
    expect(screen.getByRole('option', { name: 'No environment' })).toBeTruthy()
    expect(env.value).toBe('staging')
    expect(screen.getByRole('switch', { name: 'Enabled' }).getAttribute('aria-checked')).toBe('true')
  })
})
