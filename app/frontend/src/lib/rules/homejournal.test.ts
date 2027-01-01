// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import HomeScreen from '../../components/screens/HomeScreen.svelte'
import PlaceDialog from '../../components/dialogs/PlaceDialog.svelte'
import { app } from '$lib/app/app.svelte'
import { on } from '$lib/app/bus'
import type { Draft, Home, JournalEntry } from '$lib/home/home'
import { ui } from '$lib/app/ui.svelte'
import runMenu from '../../components/run/RunMenu.svelte?raw'
import requestEditor from '../../components/request/RequestEditor.svelte?raw'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Home page over a fake Go: a box to start from, and what was sent and run, by day.
// Before: Home showed counts, schedules and feature ideas, and nothing of what the person had done.

const entry = (patch: Partial<JournalEntry> = {}): JournalEntry => ({ id: 'send:1', kind: 'request', day: 'Today', time: '15:42', verb: 'POST', title: 'Create an order', where: 'Demo shop / orders', status: '422', level: 'fail', reason: 'sku: is out of stock', node: 'r:C1:R1', run: '', address: '', took: '', steps: [], ...patch })

const draft = (patch: Partial<Draft> = {}): Draft => ({ node: 'r:SCRATCH:R2', kind: 'request', verb: 'GET', title: 'api.test/health', ...patch })

function show(entries: JournalEntry[], home: Partial<Home> = {}) {
  fake.answer('WelcomeService.State', () => ({ version: '1.0.0', upgraded: '' }))
  fake.answer('WelcomeService.Home', () => ({ collections: 1, requests: 1, http: 1, messaging: 0, grpc: 0, datasets: 0, flows: 0, environments: 0, secretVars: 0, schedules: 0, blueprints: 0, overlays: 0, withHooks: 0, tracingOn: false, drafts: [], ...home }))
  fake.answer('WelcomeService.NeedsYou', () => ({ items: [] }))
  fake.answer('WelcomeService.Journal', () => ({ entries }))
  return render(HomeScreen)
}

beforeEach(() => {
  fake.reset()
  localStorage.clear()
  app.tabs = []
  app.active = ''
  app.pasteOffer = null
  ui.place = null
  app.tree = { name: 'Demo', folder: '', roots: [{ id: 'r:C1:R1', kind: 'request', label: 'Create an order' }], environments: [], envColours: {}, protected: [], selected: '' }
  fake.answer('RequestService.Open', () => ({ node: 'r:C1:R1' }))
  fake.answer('WorkspaceService.NoteOpened', () => undefined)
})
afterEach(cleanup)

// A line of the journal shows its buttons once it is opened.
const openLine = async (title: string) => fireEvent.click((await screen.findByText(title)).closest('button')!)

const box = () => screen.findByRole('textbox', { name: 'Start or search' })

describe('Home: the journal', () => {
  it('Given sends on two days When Home opens Then each is under its day with its time, place, status and reason', async () => {
    show([entry(), entry({ id: 'send:2', day: 'Yesterday', time: '18:05', title: 'Login', status: '200', level: 'ok', reason: '' })])

    const journal = await screen.findByRole('region', { name: 'Journal' })

    expect([...journal.querySelectorAll('h2')].map((h) => h.textContent)).toEqual(['Today', 'Yesterday'])
    expect(journal.textContent).toContain('15:42')
    expect(journal.textContent).toContain('Demo shop / orders')
    expect(journal.querySelectorAll('.why').length).toBe(0) // the reason waits for its line to be opened
    await openLine('Create an order')
    expect(screen.getByText('sku: is out of stock').classList.contains('sensitive')).toBe(true)
    expect(journal.querySelectorAll('.why').length).toBe(1)
  })

  it('Given an entry When Send again is pressed Then the request opens and its editor is asked to send', async () => {
    show([entry()])
    const asked = vi.fn()
    const off = on('send', asked)
    await openLine('Create an order')

    await fireEvent.click(await screen.findByRole('button', { name: 'Send Create an order again' }))

    await waitFor(() => expect(asked).toHaveBeenCalledTimes(1))
    off()
    expect(app.active).toBe('r:C1:R1')
    expect(fake.called('RequestService.Send')).toBe(false) // the editor sends, with its questions
  })

  it('Given a flow editor is showing When a run is asked for Then it goes through the same questions as the Run button', () => {
    expect(runMenu).toContain("on('run'")
    expect(runMenu).toMatch(/app\.active === node && !view\.run\.running && !disabled\) void launch\('all', false\)/)
  })

  it('Given nothing was sent or run When Home opens Then it says what will be listed there', async () => {
    show([])

    expect(await screen.findByText(/Nothing sent or run yet/)).toBeTruthy()
  })
})

describe('Home: repeats', () => {
  // Before: four sends of one request were four cards alike.
  it('Given the same request sent in a row with one answer Then it is one line that says how many', async () => {
    const ok = { status: '201', level: 'ok' as const, reason: '' }
    show([entry({ ...ok, id: 'send:2', time: '02:40' }), entry({ ...ok, id: 'send:1', time: '02:12' })])

    await openLine('Create an order')

    expect(screen.getByText('×2')).toBeTruthy()
    expect(screen.getByText('Sent 2 times between 02:12 and 02:40, all 201.')).toBeTruthy()
  })
})

describe('Home: reading a row by resting on it', () => {
  // Before: a row opened only on a click, so reading three of them was three clicks and three more to close.
  it('Given two rows When the mouse rests on one Then it opens, and once one is kept open the mouse opens no other', async () => {
    show([entry({ id: 'a', title: 'first', level: 'ok', reason: '', status: '200' }), entry({ id: 'b', title: 'second', node: 'r:C1:R2' })])
    const head = async (t: string) => (await screen.findByText(t)).closest('button')!
    const rest = async (t: string) => {
      await fireEvent.pointerMove((await head(t)).closest('[data-row]')!, { pointerType: 'mouse' })
    }

    await rest('first')
    expect((await head('first')).getAttribute('aria-expanded')).toBe('false') // not at once: passing over opens nothing
    await waitFor(async () => expect((await head('first')).getAttribute('aria-expanded')).toBe('true'))

    await fireEvent.click(await head('second'))
    await rest('first')
    await new Promise((r) => setTimeout(r, 260))
    expect((await head('first')).getAttribute('aria-expanded')).toBe('false')
    expect((await head('second')).getAttribute('aria-expanded')).toBe('true')
  })
})

describe('Home: what an upgrade brought', () => {
  // Before: one block of Markdown, with new things and fixes read line by line.
  it('Given notes When Home opens Then each is a line that says whether it is new or fixed, and opens to its full text', async () => {
    show([])
    fake.answer('WelcomeService.State', () => ({ version: '1.1.0', upgraded: '## 1.1.0', notes: [{ version: '1.1.0', kind: 'new', scope: 'flows', text: 'a canvas' }, { version: '1.1.0', kind: 'fixed', scope: '', text: 'a crash' }] }))
    cleanup()
    render(HomeScreen)

    const list = await screen.findByRole('group', { name: 'What is new' })
    await fireEvent.click(screen.getByText('a crash').closest('button')!)

    expect([...list.querySelectorAll('.kind')].map((k) => k.textContent)).toEqual(['new', 'fixed'])
    expect(list.querySelector('.note.whole')?.textContent).toBe('a crash')
    // The scope and the text are two words, not one.
    expect([...list.querySelectorAll('.note')][0].textContent).toBe('flows a canvas')
  })
})

describe('Home: the start box', () => {
  it('Given an address is typed When Enter is pressed Then a try-out request is made from it', async () => {
    fake.answer('WorkspaceService.NewScratchFrom', () => [])
    show([])
    const field = await box()

    await fireEvent.input(field, { target: { value: 'https://api.test/orders' } })
    await fireEvent.keyDown(field, { key: 'Enter' })

    await waitFor(() => expect(fake.callsTo('WorkspaceService.NewScratchFrom')).toHaveLength(1))
    expect(fake.callsTo('WorkspaceService.NewScratchFrom')[0]).toMatchObject(['url', 'https://api.test/orders'])
  })

  it('Given a curl command of several lines is pasted Then it is taken whole', async () => {
    // A one-line field drops the line breaks, and a continued command then does not parse.
    fake.answer('WorkspaceService.NewScratchFrom', () => [])
    show([])
    const command = 'curl https://api.test/orders \\\n  -H "Accept: application/json"'

    await fireEvent.paste(await box(), { clipboardData: { getData: () => command } })

    await waitFor(() => expect(fake.callsTo('WorkspaceService.NewScratchFrom')).toHaveLength(1))
    expect(fake.callsTo('WorkspaceService.NewScratchFrom')[0]).toMatchObject(['curl', command])
  })

  it('Given words are typed Then the journal narrows to them, and Enter searches the saved responses', async () => {
    show([entry(), entry({ id: 'send:2', title: 'Login', where: 'Demo shop / auth', status: '200', level: 'ok', reason: '' })])
    const field = await box()
    await screen.findByText('Login')

    await fireEvent.input(field, { target: { value: 'stock' } })

    await waitFor(() => expect(screen.queryByText('Login')).toBeNull())
    expect(screen.getByText('Create an order')).toBeTruthy()
    await fireEvent.keyDown(field, { key: 'Enter' })
    expect([app.paletteOpen, app.findMode, app.findSeed]).toEqual([true, true, 'stock'])
    app.paletteOpen = false
  })
})

// Before: with no collections the page said "Nothing is set up yet" in a box, and a draft that had not been sent was
// nowhere on it.
describe('Home: nothing here yet', () => {
  it('Given no collection, no draft and nothing sent When Home opens Then it is a start page with three other ways in', async () => {
    show([], { collections: 0, requests: 0 })

    const ways = await screen.findByRole('group', { name: 'Other ways to start' })

    expect([...ways.querySelectorAll('button')].map((b) => b.textContent?.trim())).toEqual(['Try it', 'Import', 'Open'])
    expect(screen.getByText('Send your first request, or bring an API you already have.')).toBeTruthy()
    expect(screen.queryByRole('region', { name: 'Journal' })).toBeNull()
    expect(screen.queryByRole('group', { name: 'Your setup' })).toBeNull()
  })

  it('Given the start page When an example is pressed Then it fills the box, ready for Enter', async () => {
    show([], { collections: 0, requests: 0 })
    const field = (await box()) as HTMLInputElement

    await fireEvent.click(await screen.findByRole('button', { name: 'api.github.com/zen' }))
    const afterAddress = [field.value, screen.queryByText('Press Enter to make a request to this address.') !== null]
    await fireEvent.click(screen.getByRole('button', { name: 'curl https://httpbin.org/get' }))

    expect(afterAddress).toEqual(['api.github.com/zen', true])
    expect(screen.getByText('Press Enter to make a request from this.')).toBeTruthy()
  })

  it('Given something was sent but there is no collection Then it is the journal, without the counts', async () => {
    show([entry()], { collections: 0, requests: 0 })

    await screen.findByRole('region', { name: 'Journal' })

    expect(screen.queryByRole('group', { name: 'Other ways to start' })).toBeNull()
    expect(screen.queryByRole('group', { name: 'Your setup' })).toBeNull()
  })
})

describe('Home: drafts', () => {
  const roots = [
    { id: 'c:SCRATCH', kind: 'collection', label: 'Scratch', scratch: true, children: [{ id: 'r:SCRATCH:R2', kind: 'request', label: 'untitled' }, { id: 'r:SCRATCH:R3', kind: 'request', label: 'untitled-2' }] },
    { id: 'c:C1', kind: 'collection', label: 'Demo shop', children: [] },
  ]

  it('Given a draft that was never sent Then it is listed as not sent yet, with Send and Save', async () => {
    show([], { collections: 0, drafts: [draft()] })

    const list = await screen.findByRole('list', { name: 'Not sent yet' })

    expect(list.textContent).toContain('api.test/health')
    expect(screen.getByRole('button', { name: 'Send api.test/health' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Save api.test/health' })).toBeTruthy()
    expect(screen.getByRole('region', { name: 'Drafts' }).textContent).toContain('1 draft is not in a collection')
    expect(screen.queryByText(/Nothing sent or run yet/)).toBeNull()
  })

  it('Given a draft that was sent Then it stands once, in the journal, with Send again and Save', async () => {
    show([entry({ node: 'r:SCRATCH:R2', title: 'api.test/health', where: 'Drafts' })], { drafts: [draft()] })

    await openLine('api.test/health')

    expect(screen.getByRole('button', { name: 'Save api.test/health' })).toBeTruthy()
    expect(screen.queryByRole('list', { name: 'Not sent yet' })).toBeNull()
  })

  it('Given an entry of a request in a collection Then it offers no Save', async () => {
    show([entry()])

    await openLine('Create an order')

    expect(screen.queryByRole('button', { name: 'Save Create an order' })).toBeNull()
    expect(screen.queryByRole('region', { name: 'Drafts' })).toBeNull()
  })

  it('Given a draft When Save is pressed Then it opens and its editor is asked for its Save dialog', async () => {
    app.tree!.roots = roots
    fake.answer('RequestService.Open', () => ({ node: 'r:SCRATCH:R2' }))
    show([], { drafts: [draft()] })
    const asked = vi.fn()
    const off = on('keep', asked)

    await fireEvent.click(await screen.findByRole('button', { name: 'Save it…' }))

    await waitFor(() => expect(asked).toHaveBeenCalledTimes(1))
    off()
    expect(app.active).toBe('r:SCRATCH:R2')
    expect(requestEditor).toContain("on('keep'")
    expect(requestEditor).toMatch(/app\.active === node && view\.inScratch\) void saveTo\(app\.tree\?\.roots\.find\(\(n\) => n\.scratch\)\?\.id\)/)
  })

  it('Given several drafts When Save them together is pressed Then one place is asked for and Go saves them there', async () => {
    app.tree!.roots = roots
    fake.answer('WorkspaceService.MoveQuestion', () => ({ text: '' }))
    fake.answer('WorkspaceService.Inside', () => [])
    fake.answer('RequestService.Keep', () => true)
    fake.answer('WorkspaceService.SaveDrafts', () => undefined)
    show([], { drafts: [draft(), draft({ node: 'r:SCRATCH:R3', title: 'api.test/users' })] })

    await fireEvent.click(await screen.findByRole('button', { name: 'Save them together…' }))
    const asked = ui.place!
    asked.done('c:C1', '', '')

    // The first collection that is not Drafts is chosen already, and Drafts is not offered.
    expect([asked.title, asked.row, asked.omit]).toEqual(['Save 2 drafts', 'c:C1', 'c:SCRATCH'])
    await waitFor(() => expect(fake.callsTo('WorkspaceService.SaveDrafts')).toHaveLength(1))
    expect(fake.callsTo('WorkspaceService.SaveDrafts')[0]).toMatchObject([['r:SCRATCH:R2', 'r:SCRATCH:R3'], 'c:C1'])
    expect(fake.called('WorkspaceService.MoveInto')).toBe(false)
  })

  it('Given a draft flow Then it can be run but is neither saved nor counted', async () => {
    show([], { drafts: [draft({ node: 'f:SCRATCH:F1', kind: 'flow', verb: 'FLOW', title: 'try it' })] })

    await screen.findByRole('button', { name: 'Run try it' })

    expect(screen.queryByRole('button', { name: 'Save try it' })).toBeNull()
    expect(screen.queryByRole('region', { name: 'Drafts' })).toBeNull()
  })

  it('Given many unsent drafts Then five are listed until all are asked for', async () => {
    show([], { drafts: Array.from({ length: 7 }, (_, i) => draft({ node: `r:SCRATCH:${i}`, title: `api.test/${i}` })) })
    const list = await screen.findByRole('list', { name: 'Not sent yet' })
    const first = list.querySelectorAll('li').length

    await fireEvent.click(screen.getByRole('button', { name: 'Show all 7' }))

    expect([first, list.querySelectorAll('li').length]).toEqual([5, 7])
  })

  it('Given words are typed Then the unsent drafts narrow to them too', async () => {
    show([], { drafts: [draft(), draft({ node: 'r:SCRATCH:R3', title: 'api.test/users' })] })
    await screen.findByRole('list', { name: 'Not sent yet' })

    await fireEvent.input(await box(), { target: { value: 'users' } })

    expect(screen.queryByRole('button', { name: 'Send api.test/health' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Send api.test/users' })).toBeTruthy()
  })
})

describe('Home: where the drafts go', () => {
  it('Given only Drafts exists When they are saved together Then it is not offered and a collection is asked for', async () => {
    // Before: Drafts stood chosen, and Save answered with an error.
    fake.answer('WorkspaceService.PlaceTargets', () => [{ row: 'c:SCRATCH', label: 'Drafts', depth: 0 }, { row: 'g:SCRATCH:x', label: 'Drafts / x', depth: 1 }])
    ui.place = { title: 'Save 2 drafts', action: 'Save', tree: 'requests', omit: 'c:SCRATCH', done: () => {} }

    render(PlaceDialog)

    expect(await screen.findByText('No collection yet. Use New collection above.')).toBeTruthy()
    expect(screen.queryAllByRole('option')).toHaveLength(0)
    expect((screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement).disabled).toBe(true)
    ui.place = null
  })
})
