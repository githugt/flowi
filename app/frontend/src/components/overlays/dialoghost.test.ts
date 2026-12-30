// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import Overlays from './Overlays.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The window's one host for questions: the prompt, the confirm and the unsaved-changes dialog that every screen opens
// through `ui`, and the context menu. The screens test that they ask; this is what the person then sees and can do.

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.menu = null
  ui.toasts = []
})
afterEach(() => {
  cleanup()
  ui.dialog = null
  ui.menu = null
})

describe('the prompt dialog', () => {
  it('Given a prompt When it opens Then it is a named dialog whose field starts with the initial text', async () => {
    render(Overlays)

    ui.prompt({ title: 'Rename request', label: 'Name', initial: 'Get orders', done: () => {} })

    const dialog = await screen.findByRole('dialog', { name: 'Rename request' })
    expect(dialog).toBeTruthy()
    await waitFor(() => expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('Get orders'))
  })

  it('Given a typed name When OK is pressed Then the caller gets the text and the dialog closes', async () => {
    const done = vi.fn()
    render(Overlays)
    ui.prompt({ title: 'New folder', label: 'Name', initial: '', done })
    const field = (await screen.findByLabelText('Name')) as HTMLInputElement

    await fireEvent.input(field, { target: { value: 'Billing' } })
    await fireEvent.click(screen.getByRole('button', { name: 'OK' }))

    expect(done).toHaveBeenCalledTimes(1)
    expect(done.mock.calls[0][0]).toBe('Billing')
    expect(ui.dialog).toBeNull()
  })

  it('Given Cancel When it is pressed Then nothing is done and a waiting caller hears the cancel', async () => {
    const done = vi.fn()
    const cancel = vi.fn()
    render(Overlays)
    ui.prompt({ title: 'Vault passphrase', label: 'Passphrase', initial: '', secret: true, done, cancel })

    await fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }))

    expect(done).not.toHaveBeenCalled()
    expect(cancel).toHaveBeenCalledTimes(1)
    expect(ui.dialog).toBeNull()
  })

  it('Given a secret prompt When it opens Then the text is hidden as a password', async () => {
    render(Overlays)

    ui.prompt({ title: 'Vault passphrase', label: 'Passphrase', initial: '', secret: true, done: () => {} })

    const field = (await screen.findByLabelText('Passphrase')) as HTMLInputElement
    expect(field.type).toBe('password')
  })

  it('Given the action fails When the answer rejects Then the dialog returns with the reason and what was typed', async () => {
    // Before: the dialog closed first, so a name that was taken lost the typed text and only a toast said why.
    render(Overlays)
    ui.prompt({ title: 'New workspace', label: 'Name', initial: '', done: () => Promise.reject(new Error('a workspace named Demo exists')) })
    const field = (await screen.findByLabelText('Name')) as HTMLInputElement
    await fireEvent.input(field, { target: { value: 'Demo' } })

    await fireEvent.click(screen.getByRole('button', { name: 'OK' }))

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('a workspace named Demo exists'))
    expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('Demo')
  })

  it('Given Escape When the prompt is open Then it closes without an answer', async () => {
    const done = vi.fn()
    render(Overlays)
    ui.prompt({ title: 'New folder', label: 'Name', initial: 'x', done })
    const dialog = await screen.findByRole('dialog', { name: 'New folder' })

    await fireEvent.keyDown(dialog, { key: 'Escape' })

    expect(ui.dialog).toBeNull()
    expect(done).not.toHaveBeenCalled()
  })

  it('Given a select When OK is pressed unchanged Then the caller is told the first choice with the text', async () => {
    // happy-dom cannot answer `:checked` on an option, which Svelte's select binding reads, so a changed choice is not driven here.
    const done = vi.fn()
    render(Overlays)
    ui.prompt({ title: 'Name the group', label: 'Name', initial: 'a', select: { label: 'Colour', options: [{ id: 'red', label: 'Red' }, { id: 'blue', label: 'Blue' }] }, done })
    const colour = (await screen.findByLabelText('Colour')) as HTMLSelectElement

    await fireEvent.click(screen.getByRole('button', { name: 'OK' }))

    expect([...colour.options].map((o) => o.textContent)).toEqual(['Red', 'Blue'])
    expect(done).toHaveBeenCalledWith('a', '', 'red')
  })
})

describe('the prompt dialog: leaving it', () => {
  const settled = () => new Promise((r) => setTimeout(r, 5))

  it('Given nothing typed When the layer behind is pressed Then the dialog closes', async () => {
    render(Overlays)
    ui.prompt({ title: 'New folder', label: 'Name', initial: '', done: () => {} })
    const dialog = await screen.findByRole('dialog', { name: 'New folder' })
    await settled()

    await fireEvent.pointerDown(dialog.parentElement as HTMLElement)

    expect(ui.dialog).toBeNull()
  })

  it('Given text typed When the layer behind is pressed by mistake Then the dialog stays and the text is kept', async () => {
    // Before: any press outside threw away what had been typed.
    render(Overlays)
    ui.prompt({ title: 'New folder', label: 'Name', initial: '', done: () => {} })
    const dialog = await screen.findByRole('dialog', { name: 'New folder' })
    await settled()
    const field = screen.getByLabelText('Name') as HTMLInputElement
    await fireEvent.input(field, { target: { value: 'Billing' } })

    await fireEvent.pointerDown(dialog.parentElement as HTMLElement)

    expect(ui.dialog?.kind).toBe('prompt')
    expect(field.value).toBe('Billing')
  })

  it('Given the dialog closes When Cancel is pressed Then the focus goes back to what opened it', async () => {
    const opener = document.createElement('button')
    document.body.append(opener)
    opener.focus()
    render(Overlays)
    ui.prompt({ title: 'New folder', label: 'Name', initial: '', done: () => {} })
    await screen.findByRole('dialog', { name: 'New folder' })

    await fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))

    await waitFor(() => expect(document.activeElement).toBe(opener))
    opener.remove()
  })

  it('Given a dialog When Tab is pressed on its last control Then the focus wraps to the first and does not leave the dialog', async () => {
    render(Overlays)
    ui.confirm('Switch to Demo?', 'Flowi restarts.', () => {}, 'Switch and restart')
    const dialog = await screen.findByRole('dialog', { name: 'Switch to Demo?' })
    await settled()
    const ok = screen.getByRole('button', { name: 'Switch and restart' })
    const first = screen.getByRole('button', { name: 'Cancel' })
    // A DOM has no layout, so give each control a box for the trap to count it as visible.
    for (const b of [first, ok]) b.getClientRects = () => [{}] as unknown as DOMRectList
    ok.focus()

    await fireEvent.keyDown(ok, { key: 'Tab' })

    expect(dialog.contains(document.activeElement)).toBe(true)
    expect(document.activeElement).toBe(first)
  })
})

describe('the confirm dialog', () => {
  it('Given a question When the action is pressed Then it runs once and the dialog closes', async () => {
    const done = vi.fn()
    render(Overlays)
    ui.confirm('Run in staging?', 'This changes data.', done, 'Run now')

    await fireEvent.click(await screen.findByRole('button', { name: 'Run now' }))

    expect(done).toHaveBeenCalledTimes(1)
    expect(ui.dialog).toBeNull()
  })

  it('Given Cancel When it is pressed Then the action does not run', async () => {
    const done = vi.fn()
    render(Overlays)
    ui.confirm('Delete Orders?', 'It goes to the trash.', done)

    await fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }))

    expect(done).not.toHaveBeenCalled()
    expect(ui.dialog).toBeNull()
  })

  it('Given a destructive action When it opens Then it is an alert dialog with the focus on Cancel, so a stray Enter does not delete', async () => {
    // Before: it looked like every other confirm, with the focus on nothing and Enter running the action.
    render(Overlays)

    ui.confirm('Delete Orders?', 'It goes to the trash.', () => {})

    const dialog = await screen.findByRole('alertdialog', { name: 'Delete Orders?' })
    expect(dialog.getAttribute('aria-describedby')).toBe('dialog-text')
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Cancel' })))
  })

  it('Given a harmless action When it opens Then it is a plain dialog', async () => {
    render(Overlays)

    ui.confirm('Switch to Demo?', 'Flowi restarts.', () => {}, 'Switch and restart')

    await screen.findByRole('dialog', { name: 'Switch to Demo?' })
    expect(screen.queryByRole('alertdialog')).toBeNull()
  })

  it('Given the action fails When it rejects Then the question stays with the reason under it', async () => {
    render(Overlays)
    ui.confirm('Delete Orders?', 'It goes to the trash.', () => Promise.reject(new Error('the file is read-only')))

    await fireEvent.click(await screen.findByRole('button', { name: 'Delete' }))

    await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('the file is read-only'))
    expect(screen.getByRole('button', { name: 'Delete' })).toBeTruthy()
  })
})

describe('the unsaved-changes dialog', () => {
  it('Given unsaved edits When Save, Discard or Cancel is pressed Then exactly that one runs', async () => {
    const save = vi.fn()
    const discard = vi.fn()
    render(Overlays)
    ui.unsaved('Close Orders?', 'It has changes.', save, discard)
    await fireEvent.click(await screen.findByRole('button', { name: "Don't save" }))

    expect(discard).toHaveBeenCalledTimes(1)
    expect(save).not.toHaveBeenCalled()

    ui.unsaved('Close Orders?', 'It has changes.', save, discard)
    await fireEvent.click(await screen.findByRole('button', { name: 'Save' }))

    expect(save).toHaveBeenCalledTimes(1)
    expect(discard).toHaveBeenCalledTimes(1)

    ui.unsaved('Close Orders?', 'It has changes.', save, discard)
    await fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }))

    expect(save).toHaveBeenCalledTimes(1)
    expect(discard).toHaveBeenCalledTimes(1)
    expect(ui.dialog).toBeNull()
  })

  it('Given custom labels When it opens Then the buttons use them', async () => {
    render(Overlays)

    ui.unsaved('Leave?', 'Edits.', () => {}, () => {}, { save: 'Save and leave', discard: 'Leave' })

    expect(await screen.findByRole('button', { name: 'Save and leave' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Leave' })).toBeTruthy()
  })
})

describe('the context menu', () => {
  it('Given a menu with a disabled entry When it opens Then its items are menu items and the disabled one cannot be chosen', async () => {
    const open = vi.fn()
    const blocked = vi.fn()
    render(Overlays)

    ui.openMenu(10, 10, [{ label: 'Open', run: open }, { label: 'Run in Runner', disabled: true, run: blocked }])

    const items = await screen.findAllByRole('menuitem', { hidden: true })
    expect(items.map((i) => i.textContent?.trim())).toEqual(['Open', 'Run in Runner'])
    await fireEvent.click(items[1])
    expect(blocked).not.toHaveBeenCalled()
    await fireEvent.click(items[0])
    expect(open).toHaveBeenCalledTimes(1)
  })

  it('Given a menu When Escape is pressed Then it closes', async () => {
    render(Overlays)
    ui.openMenu(10, 10, [{ label: 'Open', run: () => {} }])
    const menu = await screen.findByRole('menu', { hidden: true })

    await fireEvent.keyDown(menu, { key: 'Escape' })

    await waitFor(() => expect(ui.menu).toBeNull())
  })

  it('Given a menu with no items When it is asked to open Then nothing opens', () => {
    render(Overlays)

    ui.openMenu(10, 10, [])

    expect(ui.menu).toBeNull()
    expect(screen.queryByRole('menu')).toBeNull()
  })
})

describe('the toasts', () => {
  it('Given an error When it is shown Then it is announced as an alert with its code apart and can be dismissed', async () => {
    render(Overlays)

    ui.toast('cannot create the file [FLW-WRITE-002]', 'error')

    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('cannot create the file')
    expect(alert.textContent).toContain('FLW-WRITE-002')
    expect(alert.querySelector('.text')?.firstChild?.textContent).toBe('cannot create the file')
    await fireEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(ui.toasts).toHaveLength(0)
  })

  it('Given the same message twice When it is shown Then one toast counts the times', async () => {
    render(Overlays)

    ui.toast('Saved')
    ui.toast('Saved')

    await waitFor(() => expect(screen.getAllByText('Saved')).toHaveLength(1))
    expect(screen.getByText('×2')).toBeTruthy()
  })

  it('Given a toast with an action When the action is pressed Then the toast goes and the action runs', async () => {
    const undo = vi.fn()
    render(Overlays)
    ui.toast('Deleted Orders', 'info', { action: { label: 'Undo', run: undo } })

    await fireEvent.click(await screen.findByRole('button', { name: 'Undo' }))

    expect(undo).toHaveBeenCalledTimes(1)
    expect(ui.toasts).toHaveLength(0)
  })

  it('Given a note for a screen reader When it is said Then it sits in a polite status region that is not shown', async () => {
    render(Overlays)

    ui.said = 'Orders: place 2 of 5'

    const status = await screen.findByText('Orders: place 2 of 5')
    expect(status.getAttribute('role')).toBe('status')
    expect(status.getAttribute('aria-live')).toBe('polite')
    expect(status.className).toContain('sr-only')
  })
})
