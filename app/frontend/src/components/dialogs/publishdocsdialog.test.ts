// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { DocsAsk, DocsPreview, DocsPublished } from '$lib/collection/docspublish'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

import PublishDocsDialog from './PublishDocsDialog.svelte'

const ask: DocsAsk = { collection: 'C1', name: 'Shop API', requests: 42, flows: 6, notebooks: 3, folder: 'docs-site' }
const listing = (replaces = 0) => ({
  total: 4,
  replaces,
  summary: '4 files',
  groups: [
    { name: '', note: '', pages: 1, more: 0, files: [{ path: 'index.html', replaces: false, note: 'collection overview' }] },
    { name: 'notebooks/', note: '3 pages', pages: 3, more: 0, files: [{ path: 'notebooks/a.html', replaces: replaces > 0, note: '' }, { path: 'notebooks/b.html', replaces: false, note: '' }, { path: 'notebooks/c.html', replaces: false, note: '' }] },
  ],
})
const preview = (over: Partial<DocsPreview> = {}): DocsPreview => ({ folder: '/work/shop/docs-site', problem: '', listing: listing(), ...over })
const published: DocsPublished = { folder: '/work/shop/docs-site', files: 4, message: '4 files written to /work/shop/docs-site.', canReveal: false }

const box = (name: RegExp) => screen.getByRole('checkbox', { name }) as HTMLInputElement
const asked = (i = -1) => fake.callsTo('DocsService.Preview').at(i) as unknown[]

beforeEach(() => {
  fake.reset()
  fake.answer('DocsService.Ask', () => ask)
  fake.answer('DocsService.Preview', () => preview())
  fake.answer('DocsService.Publish', () => published)
})
afterEach(cleanup)

async function open(request: { scope: string; only?: 'notebooks' } = { scope: 'C1' }) {
  const onclose = vi.fn()
  render(PublishDocsDialog, { ask: request, onclose })
  await screen.findByRole('list', { name: 'Pages that will be written' })
  return onclose
}

describe('the Publish docs dialog', () => {
  it('opens with every kind ticked, the folder offered and the files that would be written listed before anything is', async () => {
    // Before: the site could only be written from the command line, without seeing what it held.
    await open()

    expect(box(/Requests/).checked && box(/Flows/).checked && box(/Notebooks/).checked).toBe(true)
    expect((screen.getByRole('textbox') as HTMLInputElement).value).toBe('docs-site')
    expect(screen.getByText('collection overview')).toBeTruthy()
    expect(screen.getByText('3 pages')).toBeTruthy()
    expect(asked()).toEqual(['C1', { requests: true, flows: true, notebooks: true }, 'docs-site'])
    expect(fake.called('DocsService.Publish')).toBe(false)
  })

  it('opens with only the notebooks ticked when it comes from a notebook', async () => {
    // Before: a notebook's Export menu had no way to write a site.
    await open({ scope: 'C1', only: 'notebooks' })

    expect(box(/Requests/).checked).toBe(false)
    expect(box(/Flows/).checked).toBe(false)
    expect(box(/Notebooks/).checked).toBe(true)
    expect(asked()[1]).toEqual({ requests: false, flows: false, notebooks: true })
  })

  it('lists the pages again when a box is unticked, and writes what the list showed', async () => {
    await open()

    await fireEvent.click(box(/Flows/))
    await waitFor(() => expect(asked()[1]).toEqual({ requests: true, flows: false, notebooks: true }))
    await fireEvent.click(screen.getByRole('button', { name: 'Publish to folder' }))

    await waitFor(() => expect(fake.callsTo('DocsService.Publish')).toHaveLength(1))
    expect(fake.callsTo('DocsService.Publish')[0]).toEqual(['C1', { requests: true, flows: false, notebooks: true }, 'docs-site'])
    expect(await screen.findByText('4 files written to /work/shop/docs-site.')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Done' })).toBeTruthy()
  })

  it('says why a folder is refused and does not offer to write to it', async () => {
    // Before: n/a. Any folder was taken, and a site could be mixed into someone else's files.
    fake.answer('DocsService.Preview', () => preview({ problem: 'That folder is outside the collection and not empty. Choose an empty folder or one in the collection.', listing: { total: 0, replaces: 0, summary: '0 files', groups: [] } }))
    render(PublishDocsDialog, { ask: { scope: 'C1' }, onclose: vi.fn() })

    expect(await screen.findByText(/outside the collection and not empty/)).toBeTruthy()

    expect((screen.getByRole('button', { name: 'Publish to folder' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('does not offer a kind the collection has none of', async () => {
    fake.answer('DocsService.Ask', () => ({ ...ask, notebooks: 0 }))
    await open()

    expect(box(/Notebooks/).disabled).toBe(true)
    expect(box(/Notebooks/).checked).toBe(false)
    expect(asked()[1]).toEqual({ requests: true, flows: true, notebooks: false })
  })

  it('shows what is replaced and says so in the summary', async () => {
    fake.answer('DocsService.Preview', () => preview({ listing: { ...listing(1), summary: '4 files, 1 of them replacing what is in the folder' } }))
    await open()

    expect(screen.getByText(/1 of them replacing what is in the folder/)).toBeTruthy()
  })

  it('shows the error of a write that failed and keeps the dialog open to try again', async () => {
    fake.answer('DocsService.Publish', () => {
      throw new Error('publishing the documentation: the folder cannot be written')
    })
    const onclose = await open()

    await fireEvent.click(screen.getByRole('button', { name: 'Publish to folder' }))

    expect(await screen.findByText(/the folder cannot be written/)).toBeTruthy()
    expect(onclose).not.toHaveBeenCalled()
    expect((screen.getByRole('button', { name: 'Publish to folder' }) as HTMLButtonElement).disabled).toBe(false)
  })

  it('offers to open the folder when the system can show it, and only then', async () => {
    fake.answer('DocsService.Publish', () => ({ ...published, canReveal: true }))
    await open()

    await fireEvent.click(screen.getByRole('button', { name: 'Publish to folder' }))
    await fireEvent.click(await screen.findByRole('button', { name: 'Open folder' }))

    expect(fake.called('DocsService.Reveal')).toBe(true)
  })
})
