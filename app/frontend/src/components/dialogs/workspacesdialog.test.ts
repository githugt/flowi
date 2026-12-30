// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { ui } from '$lib/app/ui.svelte'
import WorkspacesDialog from './WorkspacesDialog.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const ws = (over: Record<string, unknown> = {}) => ({ name: 'default-workspace', display: 'Default', avatar: '', path: '/w/default', collections: 2, open: true, next: false, hidden: false, ...over })
const texts = () => ui.toasts.map((t) => t.text)

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts.length = 0
  ui.workspaces = true
  fake.answer('WorkspaceListService.List', () => [ws(), ws({ name: 'client', display: 'Client', path: '/w/client', collections: 1, open: false })])
})
afterEach(() => {
  cleanup()
  ui.workspaces = false
})

describe('the Workspaces dialog', () => {
  it('lists the workspaces, marks the open one and does not let it be removed', async () => {
    render(WorkspacesDialog)

    await waitFor(() => expect(screen.getByText('Client')).toBeTruthy())
    expect(screen.getByText('Open')).toBeTruthy()
    expect(screen.getByText('2 collections · default-workspace')).toBeTruthy()
    expect(screen.getByText('1 collection · client')).toBeTruthy()
    const removes = screen.getAllByRole('button', { name: 'Remove…' }) as HTMLButtonElement[]
    expect(removes.map((b) => b.disabled)).toEqual([true, false])
    expect(screen.getAllByRole('button', { name: 'Switch' })).toHaveLength(1)
  })

  it('asks before switching, since Flowi restarts, and switches only when confirmed', async () => {
    fake.answer('WorkspaceListService.Switch', () => undefined)
    render(WorkspacesDialog)
    await waitFor(() => expect(screen.getByText('Client')).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Switch' }))

    expect(ui.dialog?.kind === 'confirm' && ui.dialog.title).toBe('Switch to Client?')
    expect(fake.callsTo('WorkspaceListService.Switch')).toHaveLength(0)
    if (ui.dialog?.kind === 'confirm') ui.dialog.done()
    await waitFor(() => expect(fake.callsTo('WorkspaceListService.Switch')).toEqual([['client']]))
  })

  it('removes from the list keeping the files unless asked, and says what happened to the folder', async () => {
    fake.answer('WorkspaceListService.Remove', () => ({ display: 'Client', files: false, trashed: false }))
    render(WorkspacesDialog)
    await waitFor(() => expect(screen.getByText('Client')).toBeTruthy())

    await fireEvent.click(screen.getAllByRole('button', { name: 'Remove…' })[1])
    expect(screen.getByText(/Its folder and everything in it stay on the disk/)).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Remove' }))

    await waitFor(() => expect(fake.callsTo('WorkspaceListService.Remove')).toEqual([['client', false]]))
    await waitFor(() => expect(texts()).toContain('Removed Client from the list. Its folder is still on the disk.'))
  })

  it('warns before the folder is deleted too, and passes the choice on', async () => {
    fake.answer('WorkspaceListService.Remove', () => ({ display: 'Client', files: true, trashed: true }))
    render(WorkspacesDialog)
    await waitFor(() => expect(screen.getByText('Client')).toBeTruthy())

    await fireEvent.click(screen.getAllByRole('button', { name: 'Remove…' })[1])
    await fireEvent.click(screen.getByLabelText('Also delete its files'))

    expect(screen.getByText(/Where the system has none it is erased/)).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Remove and delete files' }))
    await waitFor(() => expect(fake.callsTo('WorkspaceListService.Remove')).toEqual([['client', true]]))
    await waitFor(() => expect(texts()).toContain('Removed Client. Its folder is in the trash.'))
  })

  it('tells a refusal and keeps the question open, so nothing looks removed that is not', async () => {
    fake.answer('WorkspaceListService.Remove', () => {
      throw new Error('that workspace is the one in use: switch to another one first')
    })
    render(WorkspacesDialog)
    await waitFor(() => expect(screen.getByText('Client')).toBeTruthy())

    await fireEvent.click(screen.getAllByRole('button', { name: 'Remove…' })[1])
    await fireEvent.click(screen.getByRole('button', { name: 'Remove' }))

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('the one in use'))).toBe(true))
    expect(screen.getByRole('group', { name: 'Remove Client' })).toBeTruthy()
  })

  it('lists a workspace that was put away last, and brings it back', async () => {
    fake.answer('WorkspaceListService.List', () => [ws(), ws({ name: 'old', display: 'Old', path: '/w/old', open: false, hidden: true })])
    fake.answer('WorkspaceListService.Restore', () => undefined)
    render(WorkspacesDialog)
    await waitFor(() => expect(screen.getByText('Removed from the list')).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Bring back' }))

    await waitFor(() => expect(fake.callsTo('WorkspaceListService.Restore')).toEqual([['old']]))
    await waitFor(() => expect(texts()).toContain('Old is listed again'))
  })

  it('renames through a question that starts with the current name', async () => {
    fake.answer('WorkspaceListService.Rename', () => undefined)
    render(WorkspacesDialog)
    await waitFor(() => expect(screen.getByText('Client')).toBeTruthy())

    await fireEvent.click(screen.getAllByRole('button', { name: 'Rename' })[1])

    expect(ui.dialog?.kind === 'prompt' && ui.dialog.initial).toBe('Client')
    if (ui.dialog?.kind === 'prompt') await ui.dialog.done('Big client', '', '')
    expect(fake.callsTo('WorkspaceListService.Rename')).toEqual([['client', 'Big client']])
  })
})
