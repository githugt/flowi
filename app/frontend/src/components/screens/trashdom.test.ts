// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import type { TrashView } from '$lib/app/types'
import TrashScreen from './TrashScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Trash screen over a fake Go: what was deleted waits here, comes back with a word on where it lands, and goes for
// good only after a question that says it cannot be undone.

const item = (id: string, name: string, patch: Record<string, unknown> = {}) => ({ id, kind: 'request', name, path: `orders/${name}`, at: '2026-12-28 10:00', deleted: true, from: 'Shop', lands: 'Shop', landsNote: '', day: 'Today', where: 'Shop', what: String(patch.kind ?? 'request'), daysLeft: 29, left: 96, ...patch })
const view = (items = [item('t1', 'Get orders')], error = ''): TrashView => ({ items, after: '', purge: '30 days', error })

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
  fake.answer('TrashService.State', () => view())
})
afterEach(cleanup)

describe('the Trash screen: listing', () => {
  it('Given deleted items When it opens Then each shows its name, where it was, its kind and how long it has', async () => {
    fake.answer('TrashService.State', () => view([item('t1', 'Get orders', { where: 'Shop › orders' }), item('t2', 'Cart', { kind: 'flow', from: '', where: 'Drafts', day: 'Earlier', daysLeft: 3 })]))

    render(TrashScreen)

    await screen.findByText('Get orders')
    expect(screen.getByText('2 items · deleted for good after 30 days')).toBeTruthy()
    expect(screen.getByText('Shop › orders · request')).toBeTruthy()
    expect(screen.getByText('Drafts · flow')).toBeTruthy()
    expect(screen.getByText('29d')).toBeTruthy()
    expect(screen.getByText('3d')).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'Today' })).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'Earlier' })).toBeTruthy()
  })

  it('Given one item When it opens Then the count is singular', async () => {
    render(TrashScreen)

    await screen.findByText(/^1 item ·/)
  })

  it('Given an empty trash When it opens Then it says so and the bulk buttons are off', async () => {
    fake.answer('TrashService.State', () => view([]))

    render(TrashScreen)

    await screen.findByText('The trash is empty')
    expect((screen.getByRole('button', { name: 'Put all back' }) as HTMLButtonElement).disabled).toBe(true)
    expect((screen.getByRole('button', { name: 'Empty trash…' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('Given the collection it came from is gone When it lists Then the row says where Put back will land', async () => {
    fake.answer('TrashService.State', () => view([item('t1', 'Get orders', { lands: 'the Drafts', landsNote: 'Shop is not open any more, so it goes to the Drafts' })]))

    render(TrashScreen)

    await screen.findByText('Shop is not open any more, so it goes to the Drafts')
  })

  it('Given Go reports a problem reading the trash When it opens Then the problem is shown', async () => {
    fake.answer('TrashService.State', () => view([], 'reading the trash: permission denied'))

    render(TrashScreen)

    await screen.findByText('reading the trash: permission denied')
  })

  it('Given Go says the trash changed When the event comes Then the list follows', async () => {
    render(TrashScreen)
    await screen.findByText('Get orders')

    fake.emit('trash', view([item('t9', 'Cart totals')]))

    await screen.findByText('Cart totals')
    expect(screen.queryByText('Get orders')).toBeNull()
  })
})

describe('the Trash screen: putting back', () => {
  it('Given Put back When it is pressed Then that item goes back and a toast says where', async () => {
    fake.answer('TrashService.Restore', () => 'orders/Get orders')
    render(TrashScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'Put back' }))

    await waitFor(() => expect(fake.callsTo('TrashService.Restore')).toEqual([['t1']]))
    await waitFor(() => expect(ui.toasts.map((t) => t.text)).toContain('Put back in Shop as orders/Get orders'))
  })

  it('Given a draft collection When it is put back Then the toast names the collection', async () => {
    fake.answer('TrashService.State', () => view([item('t1', 'Scratch shop', { kind: 'collection', lands: '' })]))
    fake.answer('TrashService.Restore', () => 'Scratch shop')
    render(TrashScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'Put back' }))

    await waitFor(() => expect(ui.toasts.map((t) => t.text)).toContain('Put back the draft collection Scratch shop'))
  })

  it('Given Go refuses When Put back is pressed Then an error toast says why', async () => {
    fake.answer('TrashService.Restore', () => Promise.reject(new Error('orders/Get orders already exists')))
    render(TrashScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'Put back' }))

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('already exists'))).toBe(true))
  })

  it('Given several items When Put all back is pressed Then every one is restored and one toast says so', async () => {
    fake.answer('TrashService.State', () => view([item('t1', 'A'), item('t2', 'B')]))
    fake.answer('TrashService.Restore', (id: string) => id)
    render(TrashScreen)
    await screen.findByText(/^2 items/)

    await fireEvent.click(screen.getByRole('button', { name: 'Put all back' }))

    await waitFor(() => expect(fake.callsTo('TrashService.Restore')).toEqual([['t1'], ['t2']]))
    await waitFor(() => expect(ui.toasts.map((t) => t.text)).toContain('Put everything back'))
  })

  it('Given one of them cannot be restored When Put all back is pressed Then the others still go and the failures are counted', async () => {
    fake.answer('TrashService.State', () => view([item('t1', 'A'), item('t2', 'B'), item('t3', 'C')]))
    fake.answer('TrashService.Restore', (id: string) => (id === 't2' ? Promise.reject(new Error('exists')) : id))
    render(TrashScreen)
    await screen.findByText(/^3 items/)

    await fireEvent.click(screen.getByRole('button', { name: 'Put all back' }))

    await waitFor(() => expect(fake.callsTo('TrashService.Restore')).toHaveLength(3))
    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text === '1 could not be put back')).toBe(true))
  })
})

describe('the Trash screen: deleting for good', () => {
  const openDelete = async () => {
    await fireEvent.click(await screen.findByRole('button', { name: 'More for Get orders' }))
    ui.menu?.items[0].run()
  }

  it('Given Delete When it is pressed Then it asks first, naming the item and saying it cannot be undone', async () => {
    fake.answer('TrashService.Delete', () => '')
    render(TrashScreen)

    await openDelete()

    expect(fake.callsTo('TrashService.Delete')).toHaveLength(0)
    expect(ui.dialog?.kind).toBe('confirm')
    if (ui.dialog?.kind !== 'confirm') return
    expect(ui.dialog.text).toBe('Delete "Get orders" for good? This cannot be undone.')
    ui.dialog.done()
    await waitFor(() => expect(fake.callsTo('TrashService.Delete')).toEqual([['t1']]))
  })

  it('Given Go reports a problem deleting When the question is confirmed Then it is shown as an error', async () => {
    fake.answer('TrashService.Delete', () => 'could not delete orders/Get orders: permission denied')
    render(TrashScreen)
    await openDelete()

    if (ui.dialog?.kind === 'confirm') await ui.dialog.done()

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('permission denied'))).toBe(true))
  })

  it('Given Empty the trash When it is pressed Then it asks with the count, and Cancel leaves everything', async () => {
    fake.answer('TrashService.State', () => view([item('t1', 'A'), item('t2', 'B')]))
    fake.answer('TrashService.Empty', () => '')
    render(TrashScreen)
    await screen.findByText(/^2 items/)

    await fireEvent.click(screen.getByRole('button', { name: 'Empty trash…' }))

    expect(ui.dialog?.kind).toBe('confirm')
    if (ui.dialog?.kind !== 'confirm') return
    expect(ui.dialog.text).toBe('Delete all 2 items for good? This cannot be undone.')
    expect(fake.callsTo('TrashService.Empty')).toHaveLength(0)
    ui.dismiss()
    expect(fake.callsTo('TrashService.Empty')).toHaveLength(0)
  })

  it('Given the emptying is confirmed When it runs Then Go is asked once', async () => {
    fake.answer('TrashService.State', () => view([item('t1', 'A'), item('t2', 'B')]))
    fake.answer('TrashService.Empty', () => '')
    render(TrashScreen)
    await screen.findByText(/^2 items/)
    await fireEvent.click(screen.getByRole('button', { name: 'Empty trash…' }))

    if (ui.dialog?.kind === 'confirm') ui.dialog.done()

    await waitFor(() => expect(fake.callsTo('TrashService.Empty')).toHaveLength(1))
  })
})
