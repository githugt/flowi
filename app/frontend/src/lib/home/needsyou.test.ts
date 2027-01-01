// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { runPanelsOf } from '$lib/run/runpanels.svelte'
import { fake } from '$lib/testing/fakewails'
import { keepDismissedNeeds, openRunInInspector, readDismissedNeeds, runScheduleNow } from './needsyou'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// What the buttons of the Home page's "Needs you" and of the Schedules rows do: open the run that failed, run a
// schedule now (asking first in a protected environment), and remember what was waved away.

const flowNode = { id: 'f:C1:F1', kind: 'flow', label: 'soak' }
const tree = (protectedEnvs: string[] = []) => ({ name: 'Demo', folder: '', roots: [flowNode], environments: ['staging', 'production'], envColours: {}, protected: protectedEnvs, selected: '' }) as never

beforeEach(() => {
  fake.reset()
  localStorage.clear()
  ui.dialog = null
  ui.toasts = []
  app.tabs = []
  app.tree = tree()
  fake.answer('FlowService.Open', () => ({ node: 'f:C1:F1' }))
  fake.answer('WorkspaceService.NoteOpened', () => undefined)
})

describe('openRunInInspector', () => {
  it('Given the flow is in the workspace When a run is opened Then the flow opens with that run in the inspector', async () => {
    const opened = await openRunInInspector('f:C1:F1', 'R2')

    expect(opened).toBe(true)
    expect(app.active).toBe('f:C1:F1')
    expect(runPanelsOf('f:C1:F1').inspector).toBe('R2')
  })

  it('Given the flow is gone When a run is opened Then it says so and opens nothing', async () => {
    // Before: n/a. A run of a deleted flow has nowhere to open.
    const opened = await openRunInInspector('f:C1:GONE', 'R2')

    expect(opened).toBe(false)
    expect(ui.toasts.map((t) => t.text)).toContain('That flow is no longer in the workspace, so its run cannot be opened.')
    expect(fake.callsTo('FlowService.Open')).toHaveLength(0)
  })

  it('Given no flow is named When a run is opened Then it is the same notice', async () => {
    expect(await openRunInInspector('', 'R2')).toBe(false)
    expect(ui.toasts).toHaveLength(1)
  })
})

describe('runScheduleNow', () => {
  it('Given a notebook in a protected environment When it runs now Then it asks first and runs only on yes', async () => {
    app.tree = tree(['production'])
    fake.answer('SchedulesService.RunNow', () => '')

    await runScheduleNow({ name: 'morning', env: 'production', node: 'notebook:C1/guides/morning', notebook: 'guides/morning' })

    expect(ui.dialog).not.toBeNull()
    expect(fake.callsTo('SchedulesService.RunNow')).toHaveLength(0)
  })

  it('Given an unprotected environment When a schedule runs now Then Go runs it at once and the flow opens', async () => {
    fake.answer('SchedulesService.RunNow', () => 'f:C1:F1')

    await runScheduleNow({ name: 'nightly', env: 'staging', node: 'f:C1:F1' })

    expect(fake.callsTo('SchedulesService.RunNow')).toEqual([['nightly']])
    expect(ui.dialog).toBeNull()
    expect(app.active).toBe('f:C1:F1')
  })

  it('Given the flow is not in the workspace When a schedule runs now Then it says so and does not run', async () => {
    await runScheduleNow({ name: 'nightly', env: 'staging', node: 'f:C1:GONE' })

    expect(ui.toasts.map((t) => t.text)).toContain('The flow of nightly is not in the workspace, so it cannot run.')
    expect(fake.callsTo('SchedulesService.RunNow')).toHaveLength(0)
  })

  it('Given a protected environment When a schedule runs now Then it asks first, listing the steps that change data, and runs only when answered', async () => {
    // Before: n/a. A protected environment asks before the Run button, so the shortcut from Home must too.
    app.tree = tree(['production'])
    fake.answer('FlowService.Writes', () => ['POST /orders', 'DELETE /orders/1'])
    fake.answer('SchedulesService.RunNow', () => 'f:C1:F1')

    await runScheduleNow({ name: 'nightly', env: 'production', node: 'f:C1:F1' })

    expect(fake.callsTo('SchedulesService.RunNow')).toHaveLength(0)
    expect(ui.dialog?.kind).toBe('confirm')
    if (ui.dialog?.kind !== 'confirm') return
    expect(ui.dialog.title).toBe('Run nightly in production?')
    expect(ui.dialog.text).toContain('production is a protected environment. This flow changes data in 2 steps:')
    expect(ui.dialog.text).toContain('• POST /orders')
    expect(ui.dialog.action).toBe('Run now')
    ui.dialog.done()
    await vi.waitFor(() => expect(fake.callsTo('SchedulesService.RunNow')).toEqual([['nightly']]))
  })

  it('Given a protected environment and a flow that changes nothing When it runs now Then it runs without a question', async () => {
    app.tree = tree(['production'])
    fake.answer('FlowService.Writes', () => [])
    fake.answer('SchedulesService.RunNow', () => 'f:C1:F1')

    await runScheduleNow({ name: 'nightly', env: 'production', node: 'f:C1:F1' })

    expect(ui.dialog).toBeNull()
    expect(fake.callsTo('SchedulesService.RunNow')).toEqual([['nightly']])
  })

  it('Given the writes cannot be read in a protected environment When it runs now Then the question is asked anyway', async () => {
    // A failed check must never let a run through unasked.
    app.tree = tree(['production'])
    fake.answer('FlowService.Writes', () => Promise.reject(new Error('cannot read the flow')))

    await runScheduleNow({ name: 'nightly', env: 'production', node: 'f:C1:F1' })

    expect(ui.dialog?.kind).toBe('confirm')
    if (ui.dialog?.kind === 'confirm') expect(ui.dialog.text).toContain('could not be checked')
    expect(fake.callsTo('SchedulesService.RunNow')).toHaveLength(0)
  })

  it('Given Go refuses to run it When a schedule runs now Then an error toast says why', async () => {
    fake.answer('SchedulesService.RunNow', () => Promise.reject(new Error('schedule nightly is already running')))

    await runScheduleNow({ name: 'nightly', env: 'staging', node: 'f:C1:F1' })

    expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('already running'))).toBe(true)
  })
})

describe('the dismissed items of Needs you', () => {
  it('Given ids kept When they are read again Then the same set comes back', () => {
    keepDismissedNeeds(new Set(['failed:R2', 'missing:weekly']))

    expect([...readDismissedNeeds()].sort()).toEqual(['failed:R2', 'missing:weekly'])
  })

  it('Given the set is emptied When it is kept Then the stored key is removed', () => {
    keepDismissedNeeds(new Set(['failed:R2']))

    keepDismissedNeeds(new Set())

    expect(localStorage.length).toBe(0)
    expect(readDismissedNeeds().size).toBe(0)
  })

  it('Given storage holds something that is not a list of text When it is read Then every item shows again', () => {
    localStorage.setItem('flowi.home.needs.dismissed', '{"not":"a list"}')
    expect(readDismissedNeeds().size).toBe(0)
    localStorage.setItem('flowi.home.needs.dismissed', '[1,"failed:R2",null]')
    expect([...readDismissedNeeds()]).toEqual(['failed:R2'])
    localStorage.setItem('flowi.home.needs.dismissed', '{broken json')
    expect(readDismissedNeeds().size).toBe(0)
  })

  it('Given storage is blocked When ids are kept or read Then nothing throws and every item shows', () => {
    const refuse = () => {
      throw new Error('blocked')
    }
    vi.stubGlobal('localStorage', { getItem: refuse, setItem: refuse, removeItem: refuse })

    expect(() => keepDismissedNeeds(new Set(['failed:R2']))).not.toThrow()
    expect(() => keepDismissedNeeds(new Set())).not.toThrow()
    expect(readDismissedNeeds().size).toBe(0)
    vi.unstubAllGlobals()
  })
})
