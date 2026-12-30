// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import { ConflictView, FlowiOverlayDiffView, OverlayPreviewView, SpecUpdateView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models'
import FlowiOverlayDialog from '../overlays/FlowiOverlayDialog.svelte'
import FlowiOverlayEditor from '../overlays/FlowiOverlayEditor.svelte'
import FlowiOverlayWarning from '../overlays/FlowiOverlayWarning.svelte'
import OverlayDialog from '../overlays/OverlayDialog.svelte'
import VersionDetails from '../overlays/VersionDetails.svelte'
import ConflictDialog from './ConflictDialog.svelte'
import SpecTextDialog from './SpecTextDialog.svelte'
import SpecUpdateDialog from './SpecUpdateDialog.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.toasts = []
  ui.dialog = null
})
afterEach(cleanup)

const spec = { name: 'shop', spec: 'shop.yaml', overlays: [] }

describe('the dialog for a file that cannot be read', () => {
  it('keeps one side of a conflict, after asking', async () => {
    fake.answer('GitService.Conflict', () => new ConflictView({ file: 'flows/a.yaml', problem: 'it has git conflict markers', conflicted: true, canKeep: true }))
    fake.answer('GitService.Keep', () => undefined)
    render(ConflictDialog, { node: 'f:a', onclose: () => {} })

    await fireEvent.click(await screen.findByRole('button', { name: 'Keep theirs' }))

    expect(fake.called('GitService.Keep')).toBe(false)
    expect(ui.dialog).toMatchObject({ title: 'Keep theirs?' })
    ;(ui.dialog as unknown as { done: () => void }).done()
    expect(fake.callsTo('GitService.Keep')).toEqual([['f:a', 'theirs']])
  })

  it('does not guess when the markers are unusual', async () => {
    fake.answer('GitService.Conflict', () => new ConflictView({ file: 'a.yaml', problem: 'x', conflicted: true, canKeep: false }))
    render(ConflictDialog, { node: 'f:a', onclose: () => {} })

    expect(((await screen.findByRole('button', { name: 'Keep mine' })) as HTMLButtonElement).disabled).toBe(true)
    expect(screen.getByText(/will not guess/)).toBeTruthy()
  })
})

describe('editing the words of an imported description', () => {
  it('saves only what was changed', async () => {
    fake.answer('CollectionService.SpecTexts', () => [{ item: 'info', label: 'The API', operationId: '', fields: [{ name: 'title', value: 'Shop', original: 'Shop' }] }])
    fake.answer('CollectionService.SetSpecText', () => undefined)
    const onsaved = vi.fn()
    render(SpecTextDialog, { collection: 'c1', spec, onclose: () => {}, onsaved })

    const title = await screen.findByDisplayValue('Shop')
    await fireEvent.input(title, { target: { value: 'Shop API' } })
    await fireEvent.click(screen.getByRole('button', { name: /^Save/ }))

    await waitFor(() => expect(fake.callsTo('CollectionService.SetSpecText')).toEqual([['c1', 'shop', 'info', 'title', 'Shop API']]))
    expect(onsaved).toHaveBeenCalled()
  })
})

describe('updating from a newer description', () => {
  it('shows what would change before anything is written', async () => {
    fake.answer('ManagerService.PreviewSpecUpdate', () =>
      new SpecUpdateView({ spec: 'shop', added: ['requests/new.yaml'], changed: ['requests/pay.yaml'], removed: [], notes: [], source: 'kept', review: { compared: true, heading: '1 change', breaking: 1, safe: 0, info: 0, changes: [{ level: 'breaking', where: 'POST /pay', text: 'a required field was added', reach: [] }], summary: '', action: '', done: '' } } as never),
    )
    render(SpecUpdateDialog, { collection: 'c1', spec, onclose: () => {} })

    await fireEvent.click(screen.getByRole('button', { name: /Preview|Next|Compare/ }))

    await waitFor(() => expect(document.body.textContent).toContain('requests/new.yaml'))
    expect(screen.getByText('1 breaking')).toBeTruthy()
    expect(fake.called('ManagerService.ApplySpecUpdate')).toBe(false)
  })
})

describe('scenarios', () => {
  // Before: the box of a change was bound to a value not there yet, which Svelte refuses, so with any change to list the
  // dialog never got past "Comparing with the saved variant…".
  it('lists the changes of a request and saves them as one, with the ticked ones shared', async () => {
    fake.answer('RequestService.FlowiOverlayDiff', () => new FlowiOverlayDiffView({ ops: [{ index: 0, summary: 'set header X-Tier' }] as never, unsupported: ['the body file'], names: ['vip'], open: '' }))
    fake.answer('RequestService.SaveAsFlowiOverlay', () => false)
    render(FlowiOverlayDialog, { node: 'r:1', onclose: () => {} })
    await waitFor(() => expect(document.body.textContent).toContain('the body file'))

    await fireEvent.input(screen.getByRole('combobox', { name: 'Scenario name' }), { target: { value: 'slow' } })
    await fireEvent.click(screen.getByRole('checkbox', { name: /set header X-Tier/ }))
    await fireEvent.click(screen.getByRole('button', { name: 'Save overlay' }))

    await waitFor(() => expect(fake.callsTo('RequestService.SaveAsFlowiOverlay')).toEqual([['r:1', 'slow', '', [0], false]]))
  })

  it('opens one to edit its file and says what is wrong with it', async () => {
    fake.answer('RequestService.FlowiOverlayText', () => 'ops: []')
    fake.answer('RequestService.FlowiOverlayUses', () => [])
    fake.answer('RequestService.SaveFlowiOverlayText', () => 'line 1: unknown field')
    render(FlowiOverlayEditor, { node: 'r:1', overlays: [{ name: 'vip', description: 'VIP', shared: 1, own: 0, used: false }], current: 'vip', onclose: () => {} })

    const file = (await screen.findByRole('textbox', { name: 'Scenario file' })) as HTMLTextAreaElement
    await waitFor(() => expect(file.value).toBe('ops: []'))
    await fireEvent.input(file, { target: { value: 'opz: []' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    expect(await screen.findByText('line 1: unknown field')).toBeTruthy()
  })

  it('tells what a scenario does not fit', () => {
    render(FlowiOverlayWarning, { overlay: 'vip', notes: ['the header X-Tier is not there'], version: '2', onclose: () => {} })

    expect(screen.getByRole('alertdialog').textContent).toContain('the header X-Tier is not there')
  })

  it('writes the chosen changes to the OpenAPI Overlay', async () => {
    fake.answer('RequestService.PreviewOverlay', () => new OverlayPreviewView({ spec: 'shop', edits: 'shop.overlay.yaml', changes: [{ what: 'description of pay', target: '$.paths', saved: false }] as never, notCarried: [{ what: 'a hook', why: 'OpenAPI has none' }] as never }))
    fake.answer('RequestService.OverlayYAML', () => 'overlay: 1.0.0')
    fake.answer('RequestService.SaveToOverlay', () => undefined)
    render(OverlayDialog, { node: 'r:1', onclose: () => {} })
    await screen.findByText(/OpenAPI has none/)

    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() => expect(fake.called('RequestService.SaveToOverlay')).toBe(true))
  })

  it('renames a variant and keeps its notes', async () => {
    const onsave = vi.fn()
    render(VersionDetails, { label: '2', name: 'v2', docs: 'the new one', onsave, oncancel: () => {} })

    await fireEvent.input(screen.getByDisplayValue('v2'), { target: { value: 'beta' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    expect(onsave).toHaveBeenCalledWith('beta', 'the new one')
  })
})
