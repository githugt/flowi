import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { commandList, type PaletteContext } from './commands'
import { gotoEntries } from './goto'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// "Show run inspector" and "Show results": the palette and Find anything open the footer tabs that belong to the editor in front.
// Before: the run inspector was only reached from the flow's menu and the Runs tab, and the result lane from a strip on the response.

const ctx = (patch: Partial<PaletteContext> = {}): PaletteContext => ({ environments: [], selected: '', themes: [], theme: '', canSend: false, selectEnvironment: () => {}, setTheme: () => {}, ...patch })
const titles = (c: PaletteContext) => commandList(() => {}, c).map((x) => x.title)

beforeEach(() => fake.reset())

describe('the command list', () => {
  it('Given a request is open Then it offers to show its results, and not the run inspector', () => {
    const list = titles(ctx({ canSend: true }))

    expect(list.some((t) => t.startsWith('Show results'))).toBe(true)
    expect(list.some((t) => t.startsWith('Show run inspector'))).toBe(false)
  })

  it('Given a flow is open Then it offers to show the run inspector, and not results', () => {
    const list = titles(ctx({ canInspect: true }))

    expect(list.some((t) => t.startsWith('Show run inspector'))).toBe(true)
    expect(list.some((t) => t.startsWith('Show results'))).toBe(false)
  })

  it('Given the entries are chosen Then they run the window actions that open the tabs', () => {
    const ran: string[] = []

    commandList((a) => ran.push(a), ctx({ canSend: true, canInspect: true })).filter((c) => /^Show (results|run inspector)/.test(c.title)).forEach((c) => c.run())

    expect(ran).toEqual(['show-results', 'show-run-inspector'])
  })
})

describe('Find anything, Go to', () => {
  it('Given the panels Then the run inspector and results are among them, as window actions', () => {
    const entries = gotoEntries()

    expect(entries.find((e) => e.id === 'goto:action:show-run-inspector')?.action).toBe('show-run-inspector')
    expect(entries.find((e) => e.id === 'goto:action:show-results')?.action).toBe('show-results')
  })
})

describe('the window action', () => {
  async function windowWith(kind: string) {
    vi.resetModules()
    const { app } = await import('$lib/app/app.svelte')
    const dock = await import('$lib/footer/footerdock.svelte')
    const { ui } = await import('$lib/app/ui.svelte')
    app.tabs.push({ node: 'n:1', label: 'One', kind })
    app.active = 'n:1'
    return { app, dock, ui }
  }

  it('Given a flow is in front When Show run inspector runs Then the footer opens on the inspector', async () => {
    const { app, dock } = await windowWith('flow')

    app.onMenu('show-run-inspector')

    expect(dock.footerDock.open).toBe('inspector')
  })

  it('Given a request is in front When Show results runs Then the footer opens on results', async () => {
    const { app, dock } = await windowWith('request')

    app.onMenu('show-results')

    expect(dock.footerDock.open).toBe('results')
  })

  it('Given a request is in front When Show run inspector runs Then nothing opens, and the window says which editor to open', async () => {
    const { app, dock, ui } = await windowWith('request')

    app.onMenu('show-run-inspector')

    expect(dock.footerDock.open).toBeNull()
    expect(ui.toasts.at(-1)?.text).toMatch(/Open a flow first/)
  })
})

// Before: a load test was found only by opening the Runner on the flow: searching for "load" found nothing.
describe('the other ways to run a flow', () => {
  it('Given a flow is open When the commands are listed Then each way names the flow and runs its window action', () => {
    const ran: string[] = []
    const list = commandList((a) => ran.push(a), ctx({ canInspect: true, flowName: 'user-creation' }))

    const ways = list.filter((c) => c.title.endsWith(': user-creation'))
    ways.forEach((c) => c.run())

    expect(ways.map((c) => c.title)).toEqual(['Load test: user-creation', 'Run on a schedule: user-creation', 'Run over data: user-creation'])
    expect(ran).toEqual(['load-test', 'schedule-flow', 'run-over-data'])
  })
})
