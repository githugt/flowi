// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import CommandPalette from '../../components/shell/CommandPalette.svelte'
import { app } from '$lib/app/app.svelte'
import type { FindEntry } from '$lib/menu/find'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// "Find anything" (Cmd/Ctrl+K) over a fake Go: grouped hits, the keys, what each hit opens, and its empty states.
// Before: Cmd/Ctrl+K only narrowed the sidebar tree, so nothing inside a request, a flow or a variable could be found.

const index: FindEntry[] = [
  { id: 'r:C1:R1', kind: 'request', title: 'Match face', method: 'POST', where: 'Shop / face', node: 'r:C1:R1', fields: [{ label: 'URL', text: 'https://api.test/v1/matchFace' }] },
  { id: 'r:C1:R2', kind: 'request', title: 'Health', method: 'GET', where: 'Shop', node: 'r:C1:R2', fields: [{ label: 'URL', text: 'https://api.test/v1/health' }] },
  { id: 'f:C1:F1', kind: 'flow', title: 'Onboarding', where: 'Shop', node: 'f:C1:F1', fields: [{ label: 'Step', text: 'Send welcome mail' }] },
  { id: 'v:C1:region', kind: 'variable', title: 'region', detail: 'collection variable', where: 'Shop', screen: 'screen:collection:C1', screenLabel: 'Shop' },
  { id: 's:nightly', kind: 'schedule', title: 'nightly', detail: '0 3 * * *', screen: 'screen:schedules', screenLabel: 'Schedules', fields: [{ label: 'Flow', text: 'onboarding' }] },
]

const row = (id: string, kind: string, label: string) => ({ id, kind, label, children: [] })

async function openFind() {
  fake.answer('WorkspaceService.SearchIndex', () => index)
  fake.answer('RequestService.Open', (id: string) => ({ node: id }))
  fake.answer('FlowService.Open', (id: string) => ({ node: id }))
  app.tree = { name: 'Demo', folder: '', roots: [row('r:C1:R1', 'request', 'Match face'), row('r:C1:R2', 'request', 'Health'), row('f:C1:F1', 'flow', 'Onboarding')], environments: [], envColours: {}, protected: [], selected: '' } as never
  app.tabs = []
  app.findMode = true
  app.paletteOpen = true
  render(CommandPalette)
  const box = await screen.findByRole('searchbox', { name: 'Find anything in the workspace' })
  await waitFor(() => expect(fake.called('WorkspaceService.SearchIndex')).toBe(true))
  return box as HTMLInputElement
}

async function type(box: HTMLInputElement, text: string) {
  await fireEvent.input(box, { target: { value: text } })
}

beforeEach(() => {
  fake.reset()
  localStorage.clear()
  app.paletteOpen = false
  app.findMode = false
})
afterEach(cleanup)

describe('Find anything', () => {
  it('Given a word that is only in a URL When typed Then the request is found with the matched URL shown', async () => {
    const box = await openFind()

    await type(box, 'matchface')

    const option = await screen.findByRole('option', { name: /Match face/ })
    expect(option.textContent).toContain('URL: https://api.test/v1/matchFace')
    expect(screen.queryByRole('option', { name: /Health/ })).toBeNull()
  })

  it('Given hits of several kinds When typed Then they are in named groups, screens first and then requests', async () => {
    const box = await openFind()

    await type(box, 'o')

    await screen.findByRole('group', { name: 'Requests' })
    const names = screen.getAllByRole('group').map((g) => g.getAttribute('aria-labelledby'))
    // The window's own screens (Go to) lead: few and exact, so "trash" finds the Trash before any request with the word in it.
    expect(names).toEqual(['find-head-goto', 'find-head-request', 'find-head-flow', 'find-head-variable', 'find-head-schedule'])
  })

  it('Given the arrow keys When pressed Then the next hit is chosen, wrapping at the end', async () => {
    const box = await openFind()
    await type(box, 'o')
    await screen.findAllByRole('option')
    const selected = () => screen.getAllByRole('option').findIndex((o) => o.getAttribute('aria-selected') === 'true')

    expect(selected()).toBe(0)
    await fireEvent.keyDown(box, { key: 'ArrowDown' })
    expect(selected()).toBe(1)
    await fireEvent.keyDown(box, { key: 'ArrowUp' })
    await fireEvent.keyDown(box, { key: 'ArrowUp' })
    expect(selected()).toBe(screen.getAllByRole('option').length - 1)
  })

  it('Given a request hit When Enter is pressed Then it opens in a tab and the box closes', async () => {
    const box = await openFind()
    await type(box, 'health')
    await screen.findByRole('option', { name: /Health/ })

    await fireEvent.keyDown(box, { key: 'Enter' })

    await waitFor(() => expect(app.active).toBe('r:C1:R2'))
    expect(app.paletteOpen).toBe(false)
  })

  it('Given Ctrl+Enter When pressed on a request Then it opens behind the tab in front', async () => {
    const box = await openFind()
    app.tabs = [{ node: 'f:C1:F1', label: 'Onboarding', kind: 'flow' }] as never
    app.active = 'f:C1:F1'
    await type(box, 'health')
    await screen.findByRole('option', { name: /Health/ })

    await fireEvent.keyDown(box, { key: 'Enter', ctrlKey: true })

    await waitFor(() => expect(app.tabs.map((t) => t.node)).toContain('r:C1:R2'))
    expect(app.active).toBe('f:C1:F1')
  })

  it('Given a variable and a schedule When chosen Then each opens the screen it lives on', async () => {
    const box = await openFind()
    await type(box, 'region')
    await fireEvent.click(await screen.findByRole('option', { name: /region/ }))
    expect(app.active).toBe('screen:collection:C1')

    app.paletteOpen = true
    await type(box, 'nightly')
    await fireEvent.click(await screen.findByRole('option', { name: /nightly/ }))
    expect(app.active).toBe('screen:schedules')
  })

  it('Given Escape When pressed Then the box closes without opening anything', async () => {
    const box = await openFind()

    await fireEvent.keyDown(box, { key: 'Escape' })

    expect(app.paletteOpen).toBe(false)
    expect(app.tabs).toEqual([])
  })

  // Before: a paragraph and example buttons came before the first result.
  it('Given an empty box When it opens Then the narrowing words come after the results, and a search with no hit says so', async () => {
    const box = await openFind()

    const term = await screen.findByRole('button', { name: 'Narrow with type:' })
    const list = screen.getByRole('listbox', { name: 'Results' })
    expect(list.compareDocumentPosition(term) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(screen.queryByText(/Type to search/)).toBeNull()
    await type(box, 'zzzz')

    expect(await screen.findByText(/Nothing matches\. Try fewer words/)).toBeTruthy()
    expect(screen.queryAllByRole('option')).toHaveLength(0)
  })

  it('Given a leading > When typed Then the commands show instead of the workspace', async () => {
    const box = await openFind()

    await type(box, '>new request')

    expect(await screen.findByRole('option', { name: /New request/ })).toBeTruthy()
    expect(screen.queryByRole('group')).toBeNull()
  })

  it('Given the open tabs When the box is empty Then they lead as "Open now"', async () => {
    fake.answer('WorkspaceService.SearchIndex', () => index)
    app.tree = { name: 'Demo', folder: '', roots: [], environments: [], envColours: {}, protected: [], selected: '' } as never
    app.tabs = [{ node: 'r:C1:R2', label: 'Health', kind: 'request' }] as never
    app.findMode = true
    app.paletteOpen = true

    render(CommandPalette)

    await screen.findByRole('group', { name: 'Open now' })
    expect(screen.getByRole('option', { name: /Health/ })).toBeTruthy()
  })

  it('Given a response: term When typed Then Go is asked about the past and its saved responses are listed, and Enter opens the request', async () => {
    // Before: a saved response could be found only by opening its request and its history.
    const asked = vi.fn((_q: unknown) => [
      { id: 'response:a1', kind: 'response', title: 'Health', detail: 'Shop · GET /health', status: '503', bad: true, at: '2026-12-05 09:00', snippet: '…upstream timeout…', snippetLabel: 'Response', node: 'r:C1:R2', run: '' },
    ])
    fake.answer('WorkspaceService.SearchHistory', asked)
    const box = await openFind()

    await type(box, 'response:5xx timeout')

    await screen.findByRole('group', { name: 'Saved responses' })
    const option = await screen.findByRole('option', { name: /Health/ })
    expect(option.textContent).toContain('503')
    expect(option.textContent).toContain('upstream timeout')
    expect(asked).toHaveBeenCalledWith({ words: ['timeout'], response: ['5xx'], last: [] })
    await fireEvent.keyDown(box, { key: 'Enter' })
    await waitFor(() => expect(app.active).toBe('r:C1:R2'))
  })

  it('Given uses: When typed Then the index answers it and the past is not asked', async () => {
    const box = await openFind()
    index[0].uses = ['secret.api_key', 'api_key']

    await type(box, 'uses:api')

    await screen.findByRole('option', { name: /Match face/ })
    expect(screen.queryByRole('option', { name: /Health/ })).toBeNull()
    expect(fake.called('WorkspaceService.SearchHistory')).toBe(false)
    delete index[0].uses
  })

  it('Given hits of two kinds When a kind tab is picked Then only that kind is listed, and All brings the rest back', async () => {
    // Before: the box was one list of every kind, with no way to look at only the flows.
    const box = await openFind()
    await type(box, 'o')
    await screen.findByRole('group', { name: 'Requests' })

    await fireEvent.click(screen.getByRole('tab', { name: /^Flows/ }))

    expect(screen.getAllByRole('group').map((g) => g.getAttribute('aria-labelledby'))).toEqual(['find-head-flow'])
    await fireEvent.click(screen.getByRole('tab', { name: /^All/ }))
    expect(screen.getAllByRole('group').length).toBeGreaterThan(1)
  })

  it('Given a word that narrows When its chip is pressed Then the term is typed into the field, and a side list row toggles the same words', async () => {
    const box = await openFind()
    await type(box, 'o')
    await screen.findByRole('group', { name: 'Requests' })

    await fireEvent.click(screen.getByRole('button', { name: 'Narrow with type:' }))
    expect(box.value).toBe('o type:')
    await type(box, 'o')
    await fireEvent.click(await screen.findByRole('button', { name: /^Shop 3/ }))

    expect(box.value).toBe('o in:shop')
    await fireEvent.click(screen.getByRole('button', { name: /^Shop 3/ }))
    expect(box.value).toBe('o')
  })
})
