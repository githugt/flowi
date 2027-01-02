// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { secretAsk } from '$lib/secrets/ask.svelte'
import { fake } from '$lib/testing/fakewails'
import type { ImportView } from '$lib/app/types'
import ImportScreen from './ImportScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The import screen over a fake Go: what the preview says before anything is written, what it says when the source
// cannot be read, and the question that comes before an import that changes a request the collection has.

// The Import button ("Import", "Import 2 requests", "Import 2 items (the rest)"), and not the "Import into" chooser.
const IMPORT = /^Import( \d+ (item|request|flow)s?)?( \(the rest\))?$/

const kinds = [
  { id: 'openapi', label: 'OpenAPI', group: 'Descriptions', source: 'file', overlay: true },
  { id: 'postman', label: 'Postman', group: 'Tools', source: 'file', overlay: false },
]
const file = (rel: string, name: string, status = 'new', patch: Record<string, unknown> = {}) => ({ rel, exists: status !== 'new', remove: false, kind: 'request', name, status, existingName: '', verb: 'GET', left: false, ...patch })

const base = (patch: Partial<ImportView> = {}): ImportView => ({
  kinds, kind: 'openapi', file: '', paste: '', pasted: false, collections: [], collection: 'C1', folder: '', target: 'Shop', targetRow: 'c:C1',
  previewing: false, canPreview: true, waiting: '', previewed: false, summary: '', files: [], items: [], lossy: [], setUp: [], skipped: 0, existing: 0, canImport: false,
  notes: [], details: [], wrote: 0, duplicates: [], undoable: false, ...patch,
})
const ready = (patch: Partial<ImportView> = {}) => base({ previewed: true, summary: '2 requests', canImport: true, files: [file('requests/orders/list.req.yaml', 'List orders'), file('requests/orders/get.req.yaml', 'Get order')], ...patch })

const show = (v: ImportView) => {
  fake.answer('ImportService.State', () => v)
  return render(ImportScreen)
}

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.place = null
  ui.toasts = []
})
afterEach(cleanup)

describe('the import screen: before a preview', () => {
  it('Given no source When it opens Then it says nothing is written until Import and what it waits for', async () => {
    show(base({ canPreview: false, waiting: 'Choose a file or paste the text.' }))

    await screen.findByText(/nothing is written until you press Import/i)
    expect(screen.getByTestId('preview-waiting').textContent).toBe('Choose a file or paste the text.')
    expect(screen.queryByRole('button', { name: IMPORT })).toBeNull()
  })

  it('Given a source being read When it opens Then it says it is reading', async () => {
    show(base({ previewing: true }))

    await screen.findByTestId('preview-reading')
  })

  it('Given text on the clipboard When it is pasted anywhere on the screen Then Go gets it', async () => {
    // Before: the text had to go into a box.
    show(base())
    await screen.findByText('Drop a file here')

    // false: the event was taken, so the window's own paste offer does not open as well
    const passedOn = await fireEvent.paste(document.body, { clipboardData: { getData: () => 'curl https://api.example.test/orders' } })

    expect(passedOn).toBe(false)
    expect(fake.callsTo('ImportService.SetPaste')).toEqual([['curl https://api.example.test/orders']])
  })

  it('Given a file When it is dropped on the box Then Go gets its name and text', async () => {
    // Before: n/a. A file could only be chosen by its path.
    fake.answer('ImportService.Drop', () => undefined)
    show(base())
    const zone = await screen.findByRole('group', { name: 'What to import' })

    await fireEvent.drop(zone, { dataTransfer: { types: ['Files'], files: [{ name: 'shop.yaml', text: async () => 'openapi: 3.1.0' }] } })

    await waitFor(() => expect(fake.callsTo('ImportService.Drop')).toEqual([['shop.yaml', 'openapi: 3.1.0']]))
  })

  it('Given a pasted source When it shows Then no file box is offered and Choose a file instead lets go of the text', async () => {
    show(base({ pasted: true, paste: 'curl https://api.example.test/orders' }))

    await fireEvent.click(await screen.findByRole('button', { name: 'Choose a file instead' }))

    expect(fake.called('ImportService.SetPaste', '')).toBe(true)
    expect(fake.called('ImportService.SetFile', '')).toBe(true)
  })

  it('Given the kind When another is picked Then Go is told', async () => {
    show(base())

    await fireEvent.click(await screen.findByRole('button', { name: 'Postman' }))

    expect(fake.callsTo('ImportService.SetKind')).toEqual([['postman']])
  })

  it('Given a kind with overlays When it is chosen Then the overlay box is there, and not for a kind without', async () => {
    show(base())

    await screen.findByLabelText('Overlay')
    cleanup()
    show(base({ kind: 'postman' }))
    await screen.findByRole('button', { name: 'Postman' })
    expect(screen.queryByLabelText('Overlay')).toBeNull()
  })

  it('Given Into When it is pressed Then the place chooser opens on the row now chosen and passes the choice to Go', async () => {
    show(base())

    await fireEvent.click(await screen.findByRole('radio', { name: 'Into Shop' }))

    expect(ui.place?.title).toBe('Import into')
    expect(ui.place?.row).toBe('c:C1')
    ui.place?.done('c:C1:orders', '', '')
    expect(fake.called('ImportService.SetTarget', 'c:C1:orders')).toBe(true)
  })

  it('Given a type recognised When it shows Then it says what it recognised and that the kind was set', async () => {
    show(base({ detected: 'OpenAPI 3.1.0' }))

    expect(screen.queryByTitle(/Recognised/)).toBeNull() // only over a preview
    cleanup()
    show(ready({ detected: 'OpenAPI 3.1.0' }))
    expect((await screen.findByTitle('Recognised OpenAPI 3.1.0: the kind is set to match')).textContent).toContain('OpenAPI 3.1.0')
  })
})

describe('the import screen: the preview', () => {
  it('Given a ready preview When it shows Then it lists what would be imported and counts what is new, changed and the same', async () => {
    show(ready())

    await screen.findByText('orders/list')
    expect(screen.getByRole('radio', { name: 'Into Shop' })).toBeTruthy()
    expect(screen.getAllByTitle('new')).toHaveLength(2)
    expect(screen.getByText('new').previousElementSibling?.textContent).toBe('2')
    expect(screen.getByRole('button', { name: 'Import 2 requests' })).toBeTruthy()
  })

  it('Given a request of the preview When it is unticked Then Go leaves it out', async () => {
    // Before: every request was imported.
    show(ready())

    await fireEvent.click(await screen.findByRole('checkbox', { name: 'Import List orders' }))

    expect(fake.callsTo('ImportService.SetLeftOut')).toEqual([['requests/orders/list.req.yaml', true]])
  })

  it('Given the source cannot be read When the preview fails Then the reason is an alert, there is no Import, and Refresh asks again', async () => {
    show(base({ error: 'line 4: not a valid OpenAPI document', canPreview: true }))

    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('No preview: this cannot be imported as OpenAPI.')
    expect(alert.textContent).toContain('line 4: not a valid OpenAPI document')
    expect(screen.queryByRole('button', { name: IMPORT })).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: 'Refresh' }))
    expect(fake.called('ImportService.Preview')).toBe(true)
  })

  it('Given Import is pressed When nothing existing changes Then Go imports at once with the way to treat existing files', async () => {
    show(ready())

    await fireEvent.click(await screen.findByRole('button', { name: 'Import 2 requests' }))

    await waitFor(() => expect(fake.callsTo('ImportService.Import')).toEqual([['skip', false]]))
    expect(ui.dialog).toBeNull()
  })

  it('Given requests skipped as unreadable When Import is pressed Then it is a partial import and the button says the rest', async () => {
    show(ready({ skipped: 1, items: [{ name: 'Broken', skipped: true, problems: [{ severity: 'error', text: 'no path' }] }] } as unknown as Partial<ImportView>))

    await fireEvent.click(await screen.findByRole('button', { name: 'Import 2 requests (the rest)' }))

    await waitFor(() => expect(fake.callsTo('ImportService.Import')).toEqual([['skip', true]]))
    expect(screen.getByText('cannot be imported')).toBeTruthy()
    expect(screen.getByText('no path')).toBeTruthy()
  })

  it('Given Import is disabled by Go When the preview is ready Then the button is off', async () => {
    show(ready({ canImport: false }))

    const button = (await screen.findByRole('button', { name: 'Import 2 requests' })) as HTMLButtonElement

    expect(button.disabled).toBe(true)
  })

  it('Given what does not carry over When the preview shows Then it is listed', async () => {
    show(ready({ lossy: [{ text: 'Pre-request scripts are not imported', lines: [] }] }))

    await screen.findByText('What does not carry over')
    expect(screen.getByText('Pre-request scripts are not imported')).toBeTruthy()
  })

  // Before: one line for each operation without an operationId buried the report that mattered.
  it('Given many reports of one kind When Show is pressed Then each is listed', async () => {
    show(ready({ lossy: [{ text: '2 operations have no operationId', lines: ['GET /a has none', 'GET /b has none'] }] }))
    expect(screen.queryByText('GET /a has none')).toBeNull()

    await fireEvent.click(await screen.findByRole('button', { name: 'Show' }))

    expect(screen.getByText('GET /b has none')).toBeTruthy()
  })

  // Before: nothing said what an import set up, and the secret its authentication reads had to be found.
  it('Given a finished import with a secret to fill in When Set the value is pressed Then it asks for that secret', async () => {
    secretAsk.current = null
    show(base({ done: 'Imported 4 requests', wrote: 4, setUp: [{ label: 'Auth', name: 'key', text: 'header X-Api-Key from the secret api_key', secret: 'api_key', environment: 'library' }] }))

    await fireEvent.click(await screen.findByRole('button', { name: 'Set the value' }))

    expect(secretAsk.current).toMatchObject({ name: 'api_key', forEnv: 'library', fixedName: true })
  })

  it('Given files that exist When the preview shows Then the number and the choices say what happens to them', async () => {
    show(ready({ existing: 1, files: [file('requests/orders/list.req.yaml', 'List orders', 'differs')] }))

    await screen.findByText('1 file(s) already exist')
    expect(screen.getByText('exists: yours is kept')).toBeTruthy()
  })
})

describe('the import screen: changing requests that exist', () => {
  const dup = { rel: 'requests/orders/list.req.yaml', name: 'List orders', baseName: 'Orders list', samePath: false, action: 'overwrite', proposed: 'overwrite', why: 'the url differs' }

  it('Given a duplicate set to replace When Import is pressed Then it asks first what would change and imports only when answered', async () => {
    fake.answer('ImportService.Changes', () => [{ request: 'Orders list', action: 'overwrite', lines: ['url: /orders → /v2/orders'] }])
    show(ready({ duplicates: [dup] }))

    await fireEvent.click(await screen.findByRole('button', { name: IMPORT }))

    await waitFor(() => expect(ui.dialog?.kind).toBe('confirm'))
    expect(fake.callsTo('ImportService.Import')).toHaveLength(0)
    if (ui.dialog?.kind !== 'confirm') return
    expect(ui.dialog.title).toBe('Change requests you have?')
    expect(ui.dialog.text).toContain('Replace Orders list')
    expect(ui.dialog.text).toContain('url: /orders → /v2/orders')
    expect(ui.dialog.text).toContain('You can undo this right after.')
    ui.dialog.done()
    expect(fake.callsTo('ImportService.Import')).toEqual([['skip', false]])
  })

  it('Given Go has no changes to list When Import is pressed Then it imports without a question', async () => {
    fake.answer('ImportService.Changes', () => [])
    show(ready({ duplicates: [dup] }))

    await fireEvent.click(await screen.findByRole('button', { name: IMPORT }))

    await waitFor(() => expect(fake.callsTo('ImportService.Import')).toHaveLength(1))
    expect(ui.dialog).toBeNull()
  })

  it('Given the question is cancelled When Cancel is pressed Then nothing is imported', async () => {
    fake.answer('ImportService.Changes', () => [{ request: 'Orders list', action: 'overwrite', lines: [] }])
    show(ready({ duplicates: [dup] }))
    await fireEvent.click(await screen.findByRole('button', { name: IMPORT }))
    await waitFor(() => expect(ui.dialog?.kind).toBe('confirm'))

    ui.dismiss()

    expect(fake.callsTo('ImportService.Import')).toHaveLength(0)
  })

  it('Given a duplicate When the preview shows Then it says what it duplicates and offers what to do with it', async () => {
    show(ready({ duplicates: [{ ...dup, action: 'leave' }] }))

    await screen.findByText(/Does what “Orders list” does\. The url differs\./)
    const choice = screen.getByLabelText('What to do with List orders') as HTMLSelectElement
    expect([...choice.options].map((o) => o.textContent)).toEqual(['Leave out', 'Save as a request of its own', 'Add as a version', 'Add as a scenario', 'Replace what it sends'])
  })
})

describe('the import screen: after the import', () => {
  it('Given an import that wrote requests When it is done Then it says what was written and offers Undo for changed ones', async () => {
    show(base({ done: 'Imported 2 requests into Shop.', wrote: 2, notes: ['Kept 1 file you already had'], undoable: true }))

    const result = await screen.findByTestId('import-result')
    expect(result.textContent).toContain('Imported 2 requests into Shop.')
    expect(result.textContent).toContain('Kept 1 file you already had')
    await fireEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(fake.called('ImportService.Undo')).toBe(true)
  })

  it('Given an import that wrote nothing When it is done Then the result is a warning and there is no Open request', async () => {
    show(base({ done: 'Nothing was imported.', wrote: 0 }))

    const result = await screen.findByTestId('import-result')
    expect(result.className).toContain('warn')
    expect(screen.queryByRole('button', { name: /^Open / })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Undo' })).toBeNull()
  })

  it('Given Import something else When it is pressed Then Go starts over', async () => {
    show(base({ done: 'Imported 1 request.', wrote: 1 }))

    await fireEvent.click(await screen.findByRole('button', { name: 'Import something else' }))

    expect(fake.called('ImportService.StartOver')).toBe(true)
  })
})
