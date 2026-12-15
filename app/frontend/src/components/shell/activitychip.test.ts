// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import ActivityChip from './ActivityChip.svelte'
import { activityItems, type ActivityItem } from '$lib/run/activity'
import footer from './Footer.svelte?raw'
import mark from '../display/LiveMark.svelte?raw'
import list from './ActivityList.svelte?raw'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The footer's "N live" chip over a fake Go: nothing when nothing runs, a row for each thing that does, a click that
// goes to its tab, and a button that stops it by the call its own tab makes.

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

describe('the activity chip', () => {
  it('Given nothing going on When drawn Then the chip is there, idle, and still a button that opens the panel', async () => {
    // Before: nothing was drawn at all, so with nothing running there was no Activity in the footer to find or press.
    render(ActivityChip, { items: [] })

    const chip = screen.getByRole('button', { name: 'Activity: Idle' })
    expect(chip.getAttribute('aria-expanded')).toBe('false')
    expect(chip.textContent).toContain('Idle')
    expect(chip.querySelector('.mark')).toBeNull()
    await fireEvent.click(chip)
    const panel = screen.getByRole('dialog', { name: 'Activity' })
    expect(panel.textContent).toContain('Nothing is running')
    expect(panel.textContent).toContain('What finishes while the window is open is listed here')
    expect(screen.getByRole('button', { name: 'Schedules' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Replayer' })).toBeTruthy()
  })

  it('Given the idle panel When Schedules is pressed Then that screen opens and the panel closes', async () => {
    const { app } = await import('$lib/app/app.svelte')
    render(ActivityChip, { items: [] })
    await fireEvent.click(screen.getByRole('button', { name: 'Activity: Idle' }))

    await fireEvent.click(screen.getByRole('button', { name: 'Schedules' }))

    expect(app.active).toBe('screen:schedules')
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('Given something running When drawn Then the chip has a turning ring for what works and a blinking dot for what is held open', () => {
    // Before: one green dot and "3 live" for a flow, a send and a connection alike.
    render(ActivityChip, { items: going() })

    const chip = screen.getByRole('button', { name: 'Activity: 2 running · 1 live' })
    expect(chip.querySelector('.mark.spin')).not.toBeNull()
    expect(chip.querySelector('.mark.ok')).not.toBeNull()
    expect(chip.textContent).toContain('2 running')
    expect(chip.textContent).toContain('1 live')
  })

  it('Given a flow that ends while the panel is open When read Then it moves from running to finished and can be gone back to', async () => {
    const { app } = await import('$lib/app/app.svelte')
    app.tabs = tabs.map((t) => ({ ...t, kind: 'request' }))
    app.active = 'slow'
    const view = render(ActivityChip, { items: going() })
    await fireEvent.click(screen.getByRole('button', { name: /^Activity: 2 running/ }))

    await view.rerender({ items: going().filter((i) => i.node !== 'nightly') })

    const panel = screen.getByRole('dialog', { name: 'Activity' })
    expect(panel.textContent).toContain('Running1')
    expect(panel.textContent).toContain('Finished lately1')
    await fireEvent.click(screen.getByRole('button', { name: 'Open nightly' }))
    expect(app.active).toBe('nightly')
  })

  it('Given the replayer running When the panel is open Then it is a row that stops by the replayer call', async () => {
    const replayer = { id: 'service:replayer', kind: 'service' as const, node: 'screen:replayer', name: 'Replayer', state: 'Running', detail: 'Answering calls', stop: 'stop-replayer' as const }
    render(ActivityChip, { items: [replayer] })
    await fireEvent.click(screen.getByRole('button', { name: /^Activity: 1 live/ }))

    await fireEvent.click(screen.getByRole('button', { name: 'Stop Replayer' }))

    expect(fake.called('ReplayerService.Stop')).toBe(true)
  })

  it('Given three things going on When drawn Then the chip counts them and the list is closed', () => {
    render(ActivityChip, { items: going() })

    const chip = screen.getByRole('button', { name: /^Activity: 2 running/ })
    expect(chip.getAttribute('aria-expanded')).toBe('false')
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('Given the chip When pressed Then the list names each row with its state and a stop button', async () => {
    render(ActivityChip, { items: going() })

    await fireEvent.click(screen.getByRole('button', { name: /^Activity: 2 running/ }))

    const list = screen.getByRole('dialog', { name: 'Activity' })
    expect(list.textContent).toContain('events')
    // Before: a row said "WebSocket · wss://example.test/stream"; it is now the verb pill, the name, and the host with how long it has been open.
    expect(list.textContent).toContain('WS')
    expect(list.textContent).toContain('example.test · open for')
    expect(list.textContent).toContain('Connections kept open')
    expect(screen.getByRole('button', { name: 'Disconnect events' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Cancel nightly' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Cancel slow' })).toBeTruthy()
  })

  it('Given a row When its stop is pressed Then the call its own tab makes is made, once', async () => {
    render(ActivityChip, { items: going() })
    await fireEvent.click(screen.getByRole('button', { name: /^Activity: 2 running/ }))

    await fireEvent.click(screen.getByRole('button', { name: 'Disconnect events' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Cancel nightly' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Cancel slow' }))

    expect(fake.called('RequestService.LiveDisconnect', 'events')).toBe(true)
    expect(fake.called('FlowService.Cancel', 'nightly')).toBe(true)
    expect(fake.called('RequestService.Cancel', 'slow')).toBe(true)
    expect((screen.getByRole('button', { name: 'Disconnect events' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('Given a row When its name is pressed Then its tab comes to the front and the list closes', async () => {
    const { app } = await import('$lib/app/app.svelte')
    app.tabs = tabs.map((t) => ({ ...t, kind: 'request' }))
    app.active = 'slow'
    render(ActivityChip, { items: going() })
    await fireEvent.click(screen.getByRole('button', { name: /^Activity: 2 running/ }))

    await fireEvent.click(screen.getByText('nightly'))

    expect(app.active).toBe('nightly')
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})

describe('the activity panel kept open', () => {
  it('Given the chip has a dock When Keep open as a panel is pressed Then the dock is asked for and the popover closes', async () => {
    // Before: the list was only a popover over the footer, gone at the next click.
    const ondock = vi.fn()
    render(ActivityChip, { items: going(), ondock })
    await fireEvent.click(screen.getByRole('button', { name: /^Activity: 2 running/ }))

    await fireEvent.click(screen.getByRole('button', { name: 'Keep open as a panel' }))

    expect(ondock).toHaveBeenCalledTimes(1)
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('Given no dock When the popover opens Then there is no Keep open button', async () => {
    render(ActivityChip, { items: going() })
    await fireEvent.click(screen.getByRole('button', { name: /^Activity: 2 running/ }))

    expect(screen.queryByRole('button', { name: 'Keep open as a panel' })).toBeNull()
  })

  it('Given the footer When read Then Activity is a tab beside Details and Run log that draws the same list', () => {
    // Before: the tabs were written out in the footer; they are one list (lib/footer/footertabs) with the run inspector and results beside Activity.
    expect(footer).toContain("if (id === 'activity') return { ...base, count: hub.items.length || undefined }")
    expect(footer).toContain("{:else if open === 'activity'}")
    expect(footer).toContain('<ActivityList {hub}')
    expect(footer).toContain("hub.watch('panel', open === 'activity')")
  })
})

describe('the activity chip in the footer', () => {
  it('Given the footer When read Then the chip sits in the services group, is not behind a condition, and the words give way to it', () => {
    // Before: "Running 1 flow · 2 sends" was all the footer said, and the whole group was drawn only while something ran:
    // with nothing running there was no Activity chip to find.
    expect(footer).toContain('<ActivityChip items={activity} {hub} ondock={() => openFooterTab(\'activity\')} />')
    expect(footer).toContain('{#if running && !activity.length}')
    expect(footer).not.toContain('{#if services.length || running || activity.length}')
    expect(footer).toContain('...serviceItems(app.services)')
  })

  it('Given the marks When read Then the ring and the blink are one copy shared by the chip and the rows, on tokens, still under reduced motion', () => {
    expect(mark.match(/@keyframes/g)).toHaveLength(2)
    expect(mark).toContain('animation: markblink 1.2s var(--ease-inout) infinite')
    expect(mark).toContain('prefers-reduced-motion: reduce')
    expect(mark).not.toMatch(/#[0-9a-fA-F]{3,8}\b/)
    expect(list).not.toContain('@keyframes')
  })
})
