// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { NotebookNeed, NotebookPage, NotebooksView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { notebooks } from '$lib/notebooks/notebooks.svelte'
import { notebookDrafts as drafts } from '$lib/notebooks/drafts.svelte'
import { notebookNode } from '$lib/notebooks/notebooks'
import NotebookScreen from './NotebookScreen.svelte'

const node = notebookNode('C1', 'sign-in')
const targets = [
  { kind: 'request', path: 'auth/login', label: 'Login', method: 'POST', node: '', gives: [], description: '' },
  { kind: 'request', path: 'auth/verify', label: 'Verify', method: 'POST', node: '', gives: [], description: '' },
]
const state = (): NotebooksView => ({
  scopes: [{ scope: 'C1', label: 'Demo shop', notebooks: [{ name: 'sign-in', blocks: 2, problems: 0 }], targets }],
  styles: [],
})
const block = (over: object) => ({ index: 0, number: 1, startsAt: 0, name: '', kind: 'request', target: 'auth/login', label: 'Login', method: 'POST', node: 'r:C1:R1', gives: [], description: '', problem: '', env: '', version: '', values: {}, expect: '', assert: [], ...over })
const page = (text = 'T0', over: Partial<NotebookPage> = {}): NotebookPage => ({
  scope: 'C1', name: 'sign-in', title: 'Sign in', text,
  parts: [{ text: '# Sign in\n\nStart here.\n', block: -1, saved: '' }, { text: '', block: 0, saved: '' }, { text: '\nThen verify.\n', block: -1, saved: '' }, { text: '', block: 1, saved: '' }],
  blocks: [block({ index: 0, name: 'login', values: { email: 'ada@example.com' } }), block({ index: 1, number: 2, name: 'verify', target: 'auth/verify', label: 'Verify', values: { token: '{{blocks.login.token}}' } })],
  ...over,
}) as NotebookPage
const needs: Record<string, NotebookNeed[]> = {
  'auth/login': [{ name: 'email', where: 'body', default: '', fromEnv: false, suggest: [] }, { name: 'base_url', where: 'url', default: '', fromEnv: true, suggest: [] }],
  'auth/verify': [{ name: 'token', where: 'header Authorization', default: '', fromEnv: false, suggest: ['{{blocks.login.token}}'] }],
}
const result = (over: object) => ({ index: 0, status: 'passed', summary: '200 POST in 5ms · auth/login', http: 200, millis: 5, problem: '', lines: [], body: '', lang: '', values: [], checks: [], steps: [], ...over })
const ran = (results: object[], extra: object = {}) => ({ results, passed: 1, failed: 0, cancelled: false, page: '', ...extra }) as never

/** The pages the text can make: the file's text is T0; anything else is read as `pages[text]`, or as the file's page. */
let pages: Record<string, NotebookPage> = {}

function setup(view: 'simple' | 'advanced', file: NotebookPage = page()) {
  app.settings = { appearance: { view } } as never
  pages = { [file.text]: file }
  fake.answer('NotebooksService.State', () => state())
  fake.answer('NotebooksService.Open', () => file)
  fake.answer('NotebooksService.Preview', (_s: string, _n: string, text: string) => pages[text] ?? { ...file, text })
  fake.answer('NotebooksService.Needs', (_s: string, _t: string, _k: string, target: string) => needs[target])
}
/** What the page is once the first block's email is changed: the text T1, as Go would read it. */
const editedPage = () => (pages.T1 = page('T1', { blocks: [block({ index: 0, name: 'login', values: { email: 'grace@example.com' } }), page().blocks[1]] }))
const opened = async () => {
  render(NotebookScreen, { node })
  await waitFor(() => expect(screen.getByText('Start here.')).toBeTruthy())
}

beforeEach(() => {
  fake.reset()
  notebooks.stop()
  drafts.forget(node)
})
afterEach(cleanup)

describe('a notebook opened as a tab', () => {
  it('shows the text and a form of what each block needs, and runs nothing', async () => {
    setup('simple')

    await opened()

    expect((screen.getByLabelText('Value of email') as HTMLInputElement).value).toBe('ada@example.com')
    expect((screen.getByLabelText('Value of token') as HTMLInputElement).value).toBe('{{blocks.login.token}}')
    expect(screen.queryByLabelText('Value of base_url')).toBeNull() // the environment gives it
    expect(fake.callsTo('NotebooksService.Run')).toHaveLength(0)
    expect(drafts.isDirty(node)).toBe(false)
  })

  it('Given the Simple view Then Checks are not there, and Advanced has them shut', async () => {
    // Before: n/a. The Advanced view's section opens shut: what is in it is said in the heading.
    const withChecks = () => page('T0', { blocks: [block({ index: 0, name: 'login', values: { email: 'a' }, expect: '201', assert: ['status == 201'] }), page().blocks[1]] })
    setup('simple', withChecks())
    const { unmount } = render(NotebookScreen, { node })
    await waitFor(() => expect(screen.getByText('Start here.')).toBeTruthy())

    expect(screen.queryByText('Checks')).toBeNull()
    expect(screen.getByText(/Checks: expects 201 · 1 check/)).toBeTruthy() // said, not silently hidden
    unmount()
    cleanup()
    drafts.forget(node)

    setup('advanced', withChecks())
    await opened()
    const summaries = screen.getAllByText('Checks').map((e) => e.closest('details')!)
    expect(summaries).toHaveLength(2)
    expect(summaries.every((d) => !d.open)).toBe(true)
    expect(screen.getAllByText('expects 201 · 1 check').length).toBe(1)
  })

  it('lights the settings cog of a block that is not on its defaults', async () => {
    // Before: n/a. The environment and version of a block were two folded sections, so a changed one was easy to miss.
    setup('simple', page('T0', { blocks: [block({ index: 0, name: 'login', env: 'staging', values: { email: 'a' } }), page().blocks[1]] }))

    await opened()

    const cogs = screen.getAllByRole('button', { name: /^Settings of/ })
    expect(cogs.map((c) => c.closest('.cog')?.classList.contains('on'))).toEqual([true, false])
  })

  it('picks what an earlier block left from the Pick menu', async () => {
    setup('simple', page('T0', { blocks: [page().blocks[0], block({ index: 1, number: 2, name: 'verify', target: 'auth/verify', label: 'Verify', values: {} })] }))
    await opened()
    await waitFor(() => expect(screen.getByRole('button', { name: /Pick/ })).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: /Pick/ }))
    await fireEvent.click(await screen.findByText('login › token'))

    expect((screen.getByLabelText('Value of token') as HTMLInputElement).value).toBe('{{blocks.login.token}}')
  })

  it('Given an edited value Then only the draft changes: the tab is unsaved, nothing is written, and Save writes it', async () => {
    // Before: every edit was written to the file at once, so there was nothing to undo and the tab never said it had changed.
    setup('simple')
    editedPage()
    fake.answer('NotebooksService.SetBlock', () => 'T1')
    await opened()

    await fireEvent.input(screen.getByLabelText('Value of email'), { target: { value: 'grace@example.com' } })

    await waitFor(() => expect(drafts.isDirty(node)).toBe(true))
    expect((fake.callsTo('NotebooksService.SetBlock')[0][2] as { values: Record<string, string> }).values.email).toBe('grace@example.com')
    expect(fake.callsTo('NotebooksService.SetBlock')[0].slice(0, 2)).toEqual(['T0', 0])
    expect(fake.callsTo('NotebooksService.SaveText')).toHaveLength(0)
    expect(app.isDirty(node)).toBe(true)
    await waitFor(() => expect(screen.getByRole('button', { name: 'Save' })).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() => expect(fake.callsTo('NotebooksService.SaveText')).toEqual([['C1', 'sign-in', 'T1']]))
    expect(app.isDirty(node)).toBe(false)
  })

  it('Given a change Then Undo steps back and Discard goes back to the file', async () => {
    setup('simple')
    editedPage()
    fake.answer('NotebooksService.SetBlock', () => 'T1')
    await opened()
    await fireEvent.input(screen.getByLabelText('Value of email'), { target: { value: 'grace@example.com' } })
    await waitFor(() => expect(drafts.isDirty(node)).toBe(true))

    await fireEvent.blur(screen.getByLabelText('Value of email')) // pressing Undo takes the focus out of the field
    await fireEvent.click(screen.getByRole('button', { name: 'Undo' }))

    expect(drafts.text(node)).toBe('T0')
    expect(drafts.isDirty(node)).toBe(false)
    await waitFor(() => expect((screen.getByLabelText('Value of email') as HTMLInputElement).value).toBe('ada@example.com'))
    await fireEvent.click(screen.getByRole('button', { name: 'Redo' }))
    expect(drafts.text(node)).toBe('T1')

    await fireEvent.click(await screen.findByRole('button', { name: 'Discard' }))

    expect(drafts.text(node)).toBe('T0')
  })

  it('Given an edited block When Run is pressed Then the edit joins the draft first and the run is of the draft, not the file', async () => {
    // Before: a run was of the saved page, so an edit was written to the file before it.
    setup('simple')
    fake.answer('NotebooksService.SetBlock', () => 'T1')
    fake.answer('NotebooksService.Run', () => ran([result({ index: 0 })]))
    await opened()

    await fireEvent.input(screen.getByLabelText('Value of email'), { target: { value: 'grace@example.com' } })
    await fireEvent.click(screen.getAllByRole('button', { name: 'Run' })[0])

    await waitFor(() => expect(fake.callsTo('NotebooksService.Run')).toHaveLength(1))
    expect(fake.callsTo('NotebooksService.Run')[0].slice(0, 3)).toEqual(['C1', 'sign-in', 'T1'])
    expect(fake.callsTo('NotebooksService.SaveText')).toHaveLength(0)
  })

  it('Given a block that uses what one above it left When it is run alone Then that one runs with it, and the page says so', async () => {
    setup('simple')
    fake.answer('NotebooksService.Run', () => ran([result({ index: 0 }), result({ index: 1, summary: '204 POST' })], { passed: 2 }))
    await opened()

    await fireEvent.click(screen.getAllByRole('button', { name: 'Run' })[1])

    await waitFor(() => expect(fake.callsTo('NotebooksService.Run')).toHaveLength(1))
    expect(fake.callsTo('NotebooksService.Run')[0][4]).toEqual([0, 1])
    await waitFor(() => expect(screen.getByText(/Ran login first/)).toBeTruthy())
    expect(screen.getByText('2 passed')).toBeTruthy()
  })

  it('names what a result holds: the checks, what it extracted, and the response', async () => {
    // Before: the checks, the values it left and the body sat under one another with only the values captioned.
    setup('advanced')
    fake.answer('NotebooksService.Run', () => ran([
      result({ index: 0, status: 'failed', http: 400, checks: [{ name: 'status == 200', status: 'failed', note: 'saw 400' }], values: [{ name: 'token', value: '(redacted)' }], body: '{"error":"x"}', lang: 'json' }),
      result({ index: 1, status: 'error', http: 0, summary: 'nothing was sent', problem: 'no value for token' }),
    ], { passed: 0, failed: 2 }))
    await opened()

    await fireEvent.click(screen.getByRole('button', { name: 'Run all' }))

    await waitFor(() => expect(screen.getByText('saw 400')).toBeTruthy())
    expect(screen.getByText('Check results')).toBeTruthy()
    expect(screen.getByText(/^Extracted/)).toBeTruthy()
    expect(screen.getByText('Response')).toBeTruthy()
    expect(screen.getAllByLabelText('Response body')).toHaveLength(1)
    expect(screen.getByText('2 failed')).toBeTruthy()
  })

  it('says before a run what the block will extract, and the request description under its title', async () => {
    // Before: the values a request leaves were known only after it had been sent, and its description was not shown.
    setup('simple', page('T0', { blocks: [block({ index: 0, name: 'login', gives: ['token', 'subject'], description: 'Exchange a login for a token.', values: { email: 'a' } }), page().blocks[1]] }))

    await opened()

    expect(screen.getByText('Exchange a login for a token.')).toBeTruthy()
    expect(screen.getByText(/^Will extract/)).toBeTruthy()
    expect(screen.getByLabelText('Values it will extract').textContent).toContain('subject')
    expect(screen.getAllByRole('button', { name: 'Run' })[0].className).toContain('key-send') // the Send colour of Settings
  })

  it('shows the block name beside the title only when it says something the title does not', async () => {
    // Before: every named block wore a "named login" chip, which repeated the title of a request called Login.
    setup('simple', page('T0', { blocks: [block({ index: 0, name: 'login', values: { email: 'a' } }), block({ index: 1, number: 2, name: 'session', target: 'auth/verify', label: 'Verify', values: {} })] }))

    await opened()

    expect(screen.queryByText('blocks.login')).toBeNull()
    expect(screen.getByText('blocks.session')).toBeTruthy()
  })

  it('shows a running chip with the line along the block while it runs', async () => {
    setup('simple')
    fake.answer('NotebooksService.Run', () => new Promise(() => {}))
    await opened()

    await fireEvent.click(screen.getAllByRole('button', { name: 'Run' })[0])

    await waitFor(() => expect(screen.getAllByText(/^Running/).length).toBeGreaterThan(0))
    expect(document.querySelector('.head .track .line.run')).toBeTruthy()
  })

  it('writes the verb of every kind of request in the block header, and REQ only when there is none', async () => {
    // Before: a GraphQL, gRPC, message or database request showed a grey REQ, because only an HTTP method was written there.
    setup(
      'simple',
      page('T0', {
        parts: [{ text: '# Sign in\n\nStart here.\n', block: -1, saved: '' }, ...[0, 1, 2, 3, 4, 5].map((b) => ({ text: '', block: b, saved: '' }))],
        blocks: [
          block({ index: 0, name: 'login', method: 'POST' }),
          block({ index: 1, number: 2, name: 'query', target: 'graphql/echo', label: 'GraphQL echo', method: 'GQL' }),
          block({ index: 2, name: 'call', target: 'users/get', label: 'Get user', method: 'GRPC' }),
          block({ index: 3, name: 'socket', target: 'live/echo', label: 'Echo socket', method: 'WS' }),
          block({ index: 4, name: 'rows', target: 'db/users', label: 'Users', method: 'POSTGRES' }),
          block({ index: 5, name: 'bare', target: 'auth/verify', label: 'Verify', method: '' }),
        ],
      }),
    )

    await opened()

    for (const verb of ['POST', 'GQL', 'GRPC', 'WS', 'POSTGRES']) expect(screen.getByText(verb)).toBeTruthy()
    expect(screen.getAllByText('REQ')).toHaveLength(1)
  })

  it('opens the request when the title of its block is clicked', async () => {
    // Before: the title was text, so a block could not be followed to the request it runs.
    setup('simple')
    const found = vi.spyOn(app, 'find').mockReturnValue({ id: 'r:C1:R1', label: 'Login' } as never)
    const open = vi.spyOn(app, 'open').mockResolvedValue(undefined as never)
    await opened()

    await fireEvent.click(screen.getByRole('button', { name: 'Open Login' }))

    expect(found).toHaveBeenCalledWith('r:C1:R1')
    expect(open).toHaveBeenCalledWith({ id: 'r:C1:R1', label: 'Login' })
    found.mockRestore()
    open.mockRestore()
  })

  it('keeps the response folded and coloured, so a long one does not push the page down', async () => {
    // Before: the whole response was printed under every run as plain text.
    setup('simple')
    fake.answer('NotebooksService.Run', () => ran([result({ index: 0, body: '{"data": {"token": "x"}}', lang: 'json', values: [{ name: 'token', value: 'abc' }] })]))
    await opened()

    await fireEvent.click(screen.getAllByRole('button', { name: 'Run' })[0])

    const body = await screen.findByLabelText('Response body')
    expect((body.closest('details') as HTMLDetailsElement).open).toBe(false)
    expect(body.querySelector('.tok-string, .tok-propertyName')).toBeTruthy()
    expect(screen.getByText('json · 24 B')).toBeTruthy()
    expect(screen.getByLabelText('Extracted values').textContent).toContain('token')
  })

  it('refuses a block the library would not write and says why on the block', async () => {
    setup('simple')
    fake.answer('NotebooksService.SetBlock', () => Promise.reject(new Error('assert "status ==": unexpected end')))
    await opened()

    await fireEvent.input(screen.getByLabelText('Value of email'), { target: { value: 'x' } })

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('unexpected end'))
    expect(drafts.isDirty(node)).toBe(false)
  })

  it('Given a request picked for a new block Then the block is in the draft, the page is not saved, and Undo takes it out', async () => {
    // Before: + Add block wrote the file and reloaded the page, so there was nothing to undo and no sign it had changed.
    setup('simple')
    fake.answer('NotebooksService.AddStep', () => ({ text: 'T1', index: 2 }))
    await opened()

    await fireEvent.click(screen.getByRole('button', { name: /Add block/ }))
    await fireEvent.click((await screen.findByRole('option', { name: /Verify/ })).querySelector('button')!)

    await waitFor(() => expect(fake.callsTo('NotebooksService.AddStep')).toHaveLength(1))
    expect(fake.callsTo('NotebooksService.AddStep')[0]).toEqual(['C1', 'T0', -1, { kind: 'request', target: 'auth/verify' }])
    await waitFor(() => expect(drafts.text(node)).toBe('T1'))
    expect(fake.callsTo('NotebooksService.SaveText')).toHaveLength(0)
    expect(app.isDirty(node)).toBe(true)

    await fireEvent.click(screen.getByRole('button', { name: 'Undo' }))

    expect(drafts.text(node)).toBe('T0')
  })

  it('Given a block removed Then it is gone from the draft only, and the page offers Undo', async () => {
    setup('simple')
    fake.answer('NotebooksService.RemoveBlock', () => 'T1')
    await opened()

    await fireEvent.click(screen.getByRole('button', { name: 'More for Login' }))
    await fireEvent.click(await screen.findByText('Remove block…'))

    await waitFor(() => expect(drafts.text(node)).toBe('T1'))
    expect(fake.callsTo('NotebooksService.RemoveBlock')[0]).toEqual(['T0', 0])
    expect(fake.callsTo('NotebooksService.SaveText')).toHaveLength(0)
    expect(app.isDirty(node)).toBe(true)
  })

  it('Given text typed in Edit text Then Read shows the draft without saving', async () => {
    // Before: Read could not be reached from Edit text until the text was saved, so it was not a preview.
    setup('simple')
    pages.TYPED = page('TYPED', { parts: [{ text: '# Sign in\n\nTyped words.\n', block: -1, saved: '' }], blocks: [] })
    await opened()

    await fireEvent.click(screen.getByRole('radio', { name: 'Edit text' }))
    await fireEvent.input(screen.getByLabelText('Notebook text'), { target: { value: 'TYPED' } })
    await fireEvent.click(screen.getByRole('radio', { name: 'Read' }))

    await waitFor(() => expect(screen.getByText('Typed words.')).toBeTruthy())
    expect(drafts.isDirty(node)).toBe(true)
    expect(fake.callsTo('NotebooksService.SaveText')).toHaveLength(0)
    expect(screen.queryByText(/Leave the text/)).toBeNull()
  })

  it('says so when the notebook cannot be opened', async () => {
    setup('simple')
    fake.answer('NotebooksService.Open', () => Promise.reject(new Error('this collection has no such notebook')))

    render(NotebookScreen, { node: notebookNode('C1', 'gone') })

    await waitFor(() => expect(screen.getByText('This notebook could not be opened')).toBeTruthy())
  })

  it('writes the notebooks as a docs site from the Export menu, which opens the Publish docs dialog for this collection with only notebooks', async () => {
    // Before: the Export menu could copy one page as HTML or Markdown, and a site of the notebooks had no way in.
    setup('simple')
    ui.publishDocs = null
    await opened()

    await fireEvent.click(screen.getByRole('button', { name: /Export/ }))
    await fireEvent.click(await screen.findByText('Docs site…'))

    expect(ui.publishDocs).toEqual({ scope: 'C1', only: 'notebooks' })
  })
})
