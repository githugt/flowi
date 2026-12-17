// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import ActivityHost from '$lib/testing/ActivityHost.svelte'
import { activityItems, type ActivityItem } from '$lib/run/activity'
import footer from './Footer.svelte?raw'
import app from '../../App.svelte?raw'
import mark from '../display/LiveMark.svelte?raw'
import list from './ActivityList.svelte?raw'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Activity list over a fake Go: a row for each thing that runs, a click that goes to its tab, and a button that stops it by the
// call its own tab makes.

const tabs = [
  { node: 'events', label: 'events' },
  { node: 'nightly', label: 'nightly' },
  { node: 'slow', label: 'slow' },
]
const lives = { events: { state: 'open', target: 'wss://example.test/stream' } }
const flows = { nightly: { run: { running: true } } } as never
const requests = { events: { sending: false, type: 'async:ws' }, slow: { sending: true, type: 'http' } }
const going = (): ActivityItem[] => activityItems(tabs, lives, flows, requests)

beforeEach(() => fake.reset())
afterEach(cleanup)

describe('the activity list', () => {
  it('Given nothing going on When drawn Then the list says what shows here, with the Schedules and Replayer buttons', () => {
    // Before: the footer's Idle chip opened a popover of the same list the Activity tab had; a card in the sidebar said "Idle" a third time.
    render(ActivityHost, { items: [] })

    expect(document.body.textContent).toContain('Nothing is running')
    expect(screen.getByRole('button', { name: 'Schedules' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Replayer' })).toBeTruthy()
  })

  it('Given the idle list When Schedules is pressed Then that screen opens', async () => {
    const { app } = await import('$lib/app/app.svelte')
    render(ActivityHost, { items: [] })

    await fireEvent.click(screen.getByRole('button', { name: 'Schedules' }))

    expect(app.active).toBe('screen:schedules')
  })

  it('Given a flow that ends When read Then it moves from running to finished, and it can be gone back to', async () => {
    const { app } = await import('$lib/app/app.svelte')
    app.tabs = tabs.map((t) => ({ ...t, kind: 'request' }))
    app.active = 'slow'
    const view = render(ActivityHost, { items: going() })

    await view.rerender({ items: going().filter((i) => i.node !== 'nightly') })

    expect(document.body.textContent).toContain('Running1')
    expect(document.body.textContent).toContain('Finished lately1')
    await fireEvent.click(screen.getByRole('button', { name: 'Open nightly' }))
    expect(app.active).toBe('nightly')
  })

  it('Given the replayer running When listed Then it is a row that stops by the replayer call', async () => {
    const replayer = { id: 'service:replayer', kind: 'service' as const, node: 'screen:replayer', name: 'Replayer', state: 'Running', detail: 'Answering calls', stop: 'stop-replayer' as const }
    render(ActivityHost, { items: [replayer] })

    await fireEvent.click(screen.getByRole('button', { name: 'Stop Replayer' }))

    expect(fake.called('ReplayerService.Stop')).toBe(true)
  })

  it('Given three things going on When drawn Then the list names each row with its state and a stop button', () => {
    render(ActivityHost, { items: going() })

    expect(document.body.textContent).toContain('events')
    // Before: a row said "WebSocket · wss://example.test/stream"; it is now the verb pill, the name, and the host with how long it has been open.
    expect(document.body.textContent).toContain('WS')
    expect(document.body.textContent).toContain('example.test · open for')
    expect(document.body.textContent).toContain('Connections kept open')
    expect(screen.getByRole('button', { name: 'Disconnect events' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Cancel nightly' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Cancel slow' })).toBeTruthy()
  })

  it('Given a row When its stop is pressed Then the call its own tab makes is made, once', async () => {
    render(ActivityHost, { items: going() })

    await fireEvent.click(screen.getByRole('button', { name: 'Disconnect events' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Cancel nightly' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Cancel slow' }))

    expect(fake.called('RequestService.LiveDisconnect', 'events')).toBe(true)
    expect(fake.called('FlowService.Cancel', 'nightly')).toBe(true)
    expect(fake.called('RequestService.Cancel', 'slow')).toBe(true)
    expect((screen.getByRole('button', { name: 'Disconnect events' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('Given a row When its name is pressed Then its tab comes to the front', async () => {
    const { app } = await import('$lib/app/app.svelte')
    app.tabs = tabs.map((t) => ({ ...t, kind: 'request' }))
    app.active = 'slow'
    render(ActivityHost, { items: going() })

    await fireEvent.click(screen.getByText('nightly'))

    expect(app.active).toBe('nightly')
  })
})

describe('the activity panel', () => {
  it('Given the footer When read Then Activity is a tab beside Details and Run log that draws the same list', () => {
    // Before: the tabs were written out in the footer; they are one list (lib/footer/footertabs) with the run inspector and results beside Activity.
    expect(footer).toContain("if (id === 'activity') return { ...base, count: hub.items.length || undefined }")
    expect(footer).toContain("{:else if open === 'activity'}")
    expect(footer).toContain('<ActivityList {hub}')
    expect(footer).toContain("hub.watch('panel', open === 'activity')")
  })

  it('Given the window When asked for Activity Then the panel opens, and the footer has no chip of its own', () => {
    // Before: the Idle chip in the footer opened a popover over the same list the Activity tab held.
    expect(footer).toContain("onMount(() => on('activity', () => openFooterTab('activity')))")
    expect(footer).not.toContain('ActivityChip')
    expect(footer).toContain('{#if running && !activity.length}')
    expect(app).toContain('createActivityHub(() => activity)')
    expect(app).toContain('<Footer {hub} />')
  })
})

describe('the marks of Activity', () => {
  it('Given the marks When read Then the ring and the blink are one copy shared by the chip and the rows, on tokens, still under reduced motion', () => {
    expect(mark.match(/@keyframes/g)).toHaveLength(2)
    expect(mark).toContain('animation: markblink 1.2s var(--ease-inout) infinite')
    expect(mark).toContain('prefers-reduced-motion: reduce')
    expect(mark).not.toMatch(/#[0-9a-fA-F]{3,8}\b/)
    expect(list).not.toContain('@keyframes')
  })
})
