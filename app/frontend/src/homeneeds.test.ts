// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from './lib/fakewails'
import HomeScreen from './HomeScreen.svelte'
import { app } from './lib/app.svelte'
import { runPanelsOf } from './lib/runpanels.svelte'
import type { NeedsYouItem } from './lib/home'

vi.mock('@wailsio/runtime', async () => (await import('./lib/fakewails')).fake.runtime())
vi.mock('../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('./lib/fakewails')).fake.bridge())

// The Home page over a fake Go: it leads with what needs the person and says nothing when nothing does.
// Before: Home held counters and tips, so a schedule that failed in the night was found by opening run history flow by flow.

const item = (patch: Partial<NeedsYouItem> = {}): NeedsYouItem => ({
  id: 'failed:R2', kind: 'failed', level: 'fail', title: 'nightly failed', detail: 'Ran soak in staging, started by schedule nightly, 6 m 12 s.',
  at: '2026-12-05 03:00', schedule: 'nightly', node: 'f:C1:F1', run: 'R2', env: 'staging', missing: [], ...patch,
})

const home = () => ({ collections: 1, requests: 3, http: 3, messaging: 0, grpc: 0, datasets: 0, flows: 1, environments: 1, secretVars: 0, schedules: 1, blueprints: 0, overlays: 0, withHooks: 0, tracingOn: false, ideas: [] })

function show(items: NeedsYouItem[], schedules = 1) {
  fake.answer('WelcomeService.State', () => ({ version: '1.0.0', upgraded: '' }))
  fake.answer('WelcomeService.Home', () => ({ ...home(), schedules }))
  fake.answer('WelcomeService.NeedsYou', () => ({ items }))
  return render(HomeScreen)
}

beforeEach(() => {
  fake.reset()
  localStorage.clear()
  app.tabs = []
  app.tree = { name: 'Demo', folder: '', roots: [{ id: 'f:C1:F1', kind: 'flow', label: 'soak' }], environments: ['staging'], envColours: {}, protected: [], selected: 'staging' }
})
afterEach(cleanup)

describe('Home: Needs you', () => {
  it('Given nothing needs the person When Home opens Then no section, no empty box and no all-clear line is drawn', async () => {
    const { container } = show([])

    await waitFor(() => expect(fake.called('WelcomeService.NeedsYou')).toBe(true))
    await screen.findByText('Your setup')
    expect(screen.queryByText('Needs you')).toBeNull()
    expect(container.querySelector('.needs')).toBeNull()
    expect(container.textContent).not.toMatch(/all good|nothing needs/i)
  })

  it('Given a schedule failed When Home opens Then it leads with the title, when, the reason and the way to the run', async () => {
    show([item()])

    await screen.findByText('nightly failed')
    expect(screen.getByRole('region', { name: 'Needs you' })).toBeTruthy()
    expect(screen.getByText(/started by schedule nightly, 6 m 12 s/)).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Open the run' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Open schedules' })).toBeTruthy()
  })

  it('Given a failed run When Open the run is pressed Then the flow opens with that run in the run inspector', async () => {
    fake.answer('FlowService.Open', () => ({ node: 'f:C1:F1' }))
    fake.answer('WorkspaceService.NoteOpened', () => undefined)
    show([item()])

    await fireEvent.click(await screen.findByRole('button', { name: 'Open the run' }))

    await waitFor(() => expect(app.active).toBe('f:C1:F1'))
    expect(runPanelsOf('f:C1:F1').inspector).toBe('R2')
  })

  it('Given the schedule lacks values When it opens Then the one action adds the rows the environment has no row for', async () => {
    const calls: unknown[] = []
    fake.answer('EnvironmentService.Open', () => ({ rows: [{ name: 'token', value: '', secret: true, secretSet: false, override: false, kind: '' }] }))
    fake.answer('EnvironmentService.SetRows', (...a: unknown[]) => void calls.push(a))
    fake.answer('PassphraseService.Unlock', () => undefined)
    app.tree = { ...app.tree!, roots: [...app.tree!.roots, { id: 'environments', kind: 'environments', label: 'Environments', children: [{ id: 'e:staging', kind: 'environment', label: 'staging' }] }] }
    show([item({ id: 'missing:weekly', kind: 'missing', level: 'warn', title: 'weekly will fail in staging', detail: 'Missing: token (no value) · region (not defined).', at: '', run: '', schedule: 'weekly', missing: [{ name: 'token', secret: true, declared: true }, { name: 'region', secret: false, declared: false }] })])

    await fireEvent.click(await screen.findByRole('button', { name: 'Set in staging…' }))

    await waitFor(() => expect(calls.length).toBe(1))
    const rows = (calls[0] as [string, { name: string; secret: boolean }[]])[1]
    expect(rows.map((r) => r.name)).toEqual(['token', 'region'])
    expect(screen.queryByRole('button', { name: 'Open the run' })).toBeNull()
  })

  it('Given an item is dismissed When Home opens again Then it stays away, and a new run brings it back', async () => {
    const first = show([item()])
    await fireEvent.click(await screen.findByRole('button', { name: 'Dismiss nightly failed' }))
    expect(screen.queryByText('nightly failed')).toBeNull()
    expect(screen.getByRole('button', { name: 'Show 1 hidden problem' })).toBeTruthy()
    first.unmount()

    show([item()])
    await screen.findByText('Your setup')
    await waitFor(() => expect(fake.callsTo('WelcomeService.NeedsYou').length).toBe(2))
    expect(screen.queryByText('nightly failed')).toBeNull()
    cleanup()

    show([item({ id: 'failed:R3', run: 'R3' })])
    await screen.findByText('nightly failed')
  })
})

describe('Home: reporting back, explained', () => {
  it('Given no schedule exists When Home opens Then it says what it reports and offers to schedule a flow', async () => {
    // Before: with no schedules the sections for them were left out without a word, so nothing said Home reports back at all.
    show([], 0)

    const card = await screen.findByRole('region', { name: 'Home reports back' })
    expect(card.textContent).toContain('what happened while you were away')
    expect(card.textContent).toContain('nothing is scheduled')
    await fireEvent.click(screen.getByRole('button', { name: 'Schedule a flow' }))
    expect(app.active).toBe('screen:schedules')
  })

  it('Given schedules exist and nothing needs the person When Home opens Then the explanation is not drawn', async () => {
    const { container } = show([], 1)
    await waitFor(() => expect(fake.called('WelcomeService.NeedsYou')).toBe(true))
    await screen.findByText('Your setup')

    expect(container.querySelector('.report')).toBeNull()
  })

  it('Given no schedule but something that needs the person When Home opens Then Needs you leads and the explanation waits', async () => {
    const { container } = show([item()], 0)

    await screen.findByRole('region', { name: 'Needs you' })
    expect(container.querySelector('.report')).toBeNull()
  })
})

describe('Home: the page of a report', () => {
  it('Given a schedule with runs When Home opens Then it is listed with the strip of its last runs, beside a way to all of them', async () => {
    // Before: Home counted schedules in a tile and said nothing of how their runs went.
    fake.answer('SchedulesService.State', () => ({
      runner: { state: 'running', notes: [], upcoming: [], triggerAddr: '' }, flows: [], environments: [], triggerAddr: '', hasToken: false,
      schedules: [{ name: 'nightly-soak', when: 'Every day at 03:00', cron: '0 3 * * *', disabled: false, last: { status: 'failed', bad: true, run: 'R2', at: '2026-12-05 03:00', took: '', trigger: '', env: '' }, history: [{ run: 'R1', status: 'passed', at: '2026-12-04 03:00' }, { run: 'R2', status: 'failed', at: '2026-12-05 03:00' }] }],
    }))
    show([])

    const list = await screen.findByRole('list', { name: 'Schedules' })

    expect(list.textContent).toContain('nightly-soak')
    expect(list.querySelector('[role="img"]')?.getAttribute('aria-label')).toBe('Last 2 runs: 1 passed, 1 failed')
    expect(screen.getByRole('button', { name: 'All schedules' })).toBeTruthy()
  })

  it('Given Home is open When it is read Then it opens with a greeting for the hour and a Dismiss button for each need, not an icon alone', async () => {
    show([item()])

    const dismiss = await screen.findByRole('button', { name: 'Dismiss nightly failed' })

    expect(dismiss.textContent).toBe('Dismiss')
    expect(document.querySelector('h1')?.textContent).toMatch(/^Good (morning|afternoon|evening)$/)
  })
})
