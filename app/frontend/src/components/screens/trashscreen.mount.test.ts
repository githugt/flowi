// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { ui } from '$lib/app/ui.svelte'
import type { TrashView } from '$lib/app/types'
import TrashScreen from './TrashScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const item = (over: Partial<TrashView['items'][number]> = {}): TrashView['items'][number] => ({
  id: 't1', kind: 'request', name: 'Login', path: 'auth/login', at: new Date().toISOString(), deleted: true, from: 'Shop', lands: 'Shop', landsNote: '', day: 'Today', where: 'Shop', what: 'request', daysLeft: 29, left: 96, ...over,
})
const view = (items = [item()]): TrashView => ({ items, after: '', purge: '30 days' })
const texts = () => ui.toasts.map((t) => t.text)

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts.length = 0
  fake.answer('TrashService.State', () => view())
})
afterEach(cleanup)

describe('the Trash screen, mounted', () => {
  it('lists what was deleted with where it came from, and says when the trash is empty', async () => {
    render(TrashScreen)
    await waitFor(() => expect(screen.getByText('Login')).toBeTruthy())
    expect(screen.getByText('Shop · request')).toBeTruthy()
    expect(screen.getByText('1 item · deleted for good after 30 days')).toBeTruthy()
    cleanup()

    fake.answer('TrashService.State', () => view([]))
    render(TrashScreen)

    await waitFor(() => expect(screen.getByText('The trash is empty')).toBeTruthy())
    expect((screen.getByRole('button', { name: 'Put all back' }) as HTMLButtonElement).disabled).toBe(true)
    expect((screen.getByRole('button', { name: 'Empty trash…' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('puts an item back and says where it went; a failure is told and nothing else happens', async () => {
    fake.answer('TrashService.Restore', () => 'auth/login')
    render(TrashScreen)
    await waitFor(() => expect(screen.getByText('Login')).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Put back' }))

    await waitFor(() => expect(texts()).toContain('Put back in Shop as auth/login'))
    expect(fake.callsTo('TrashService.Restore')).toEqual([['t1']])
    fake.answer('TrashService.Restore', () => {
      throw new Error('nothing in the trash is called "t1"')
    })

    await fireEvent.click(screen.getByRole('button', { name: 'Put back' }))

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('nothing in the trash'))).toBe(true))
  })

  it('asks before deleting for good, deletes only when confirmed, and shows a refusal', async () => {
    fake.answer('TrashService.Delete', () => '')
    render(TrashScreen)
    await waitFor(() => expect(screen.getByText('Login')).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'More for Login' }))
    ui.menu?.items[0].run()

    expect(ui.dialog?.kind).toBe('confirm')
    expect(fake.callsTo('TrashService.Delete')).toHaveLength(0)
    fake.answer('TrashService.Delete', () => 'the file is in use')
    if (ui.dialog?.kind === 'confirm') await ui.dialog.done()
    await waitFor(() => expect(fake.callsTo('TrashService.Delete')).toEqual([['t1']]))
    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text === 'the file is in use')).toBe(true))
  })

  it('empties the trash only after the question that says how many items go', async () => {
    fake.answer('TrashService.State', () => view([item(), item({ id: 't2', name: 'Verify', path: 'auth/verify' })]))
    fake.answer('TrashService.Empty', () => '')
    render(TrashScreen)
    await waitFor(() => expect(screen.getByText(/^2 items/)).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Empty trash…' }))

    expect(ui.dialog?.kind).toBe('confirm')
    expect(ui.dialog?.kind === 'confirm' && ui.dialog.text).toContain('Delete all 2 items for good')
    expect(fake.callsTo('TrashService.Empty')).toHaveLength(0)
    if (ui.dialog?.kind === 'confirm') await ui.dialog.done()
    await waitFor(() => expect(fake.callsTo('TrashService.Empty')).toHaveLength(1))
  })

  it('puts everything back and counts the ones that could not come back', async () => {
    fake.answer('TrashService.State', () => view([item(), item({ id: 't2', name: 'Verify', path: 'auth/verify' })]))
    fake.answer('TrashService.Restore', (id: string) => {
      if (id === 't2') throw new Error('gone')
      return 'auth/login'
    })
    render(TrashScreen)
    await waitFor(() => expect(screen.getByText(/^2 items/)).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Put all back' }))

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text === '1 could not be put back')).toBe(true))
    expect(fake.callsTo('TrashService.Restore')).toEqual([['t1'], ['t2']])
  })
})
