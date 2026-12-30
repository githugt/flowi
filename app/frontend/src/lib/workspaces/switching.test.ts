// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import { confirmSwitch, newWorkspace } from './switching'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// Switching workspace restarts Flowi, so the question says what happens to unsaved work and nothing happens before it.

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
})

describe('confirmSwitch', () => {
  it('Given a workspace When a switch is asked Then it asks first, saying Flowi restarts and what happens to unsaved work', () => {
    confirmSwitch({ name: 'demo', display: 'Demo' })

    expect(fake.callsTo('WorkspaceListService.Switch')).toHaveLength(0)
    expect(ui.dialog?.kind).toBe('confirm')
    if (ui.dialog?.kind !== 'confirm') return
    expect(ui.dialog.title).toBe('Switch to Demo?')
    expect(ui.dialog.text).toContain('Flowi restarts to open Demo.')
    expect(ui.dialog.text).toContain('environment changes that are not saved are lost')
    expect(ui.dialog.action).toBe('Switch and restart')
  })

  it('Given the question is answered When it is confirmed Then Go switches to that workspace by name', () => {
    fake.answer('WorkspaceListService.Switch', () => undefined)
    confirmSwitch({ name: 'demo', display: 'Demo' }, 'Made Demo.')

    if (ui.dialog?.kind === 'confirm') {
      expect(ui.dialog.text.startsWith('Made Demo. Flowi restarts')).toBe(true)
      ui.dialog.done()
    }

    expect(fake.callsTo('WorkspaceListService.Switch')).toEqual([['demo']])
  })

  it('Given Go cannot switch When it is confirmed Then an error toast says why', async () => {
    fake.answer('WorkspaceListService.Switch', () => Promise.reject(new Error('the workspace folder is gone')))
    confirmSwitch({ name: 'demo', display: 'Demo' })

    if (ui.dialog?.kind === 'confirm') ui.dialog.done()

    await vi.waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('the workspace folder is gone'))).toBe(true))
  })

  it('Given the question is dismissed When it closes Then nothing is switched', () => {
    confirmSwitch({ name: 'demo', display: 'Demo' })

    ui.dismiss()

    expect(fake.callsTo('WorkspaceListService.Switch')).toHaveLength(0)
  })
})

describe('newWorkspace', () => {
  it('Given a name When it is accepted Then the workspace is made, the list is read again and the switch is offered', async () => {
    fake.answer('WorkspaceListService.Create', (name: string) => ({ name: name.toLowerCase(), display: name }))
    const after = vi.fn()
    newWorkspace(after)
    expect(ui.dialog?.kind).toBe('prompt')

    if (ui.dialog?.kind === 'prompt') await ui.dialog.done('Billing', '', '')

    expect(fake.callsTo('WorkspaceListService.Create')).toEqual([['Billing']])
    expect(after).toHaveBeenCalledTimes(1)
    expect(ui.dialog?.kind).toBe('confirm')
    if (ui.dialog?.kind === 'confirm') {
      expect(ui.dialog.title).toBe('Switch to Billing?')
      expect(ui.dialog.text.startsWith('Made Billing.')).toBe(true)
    }
  })

  it('Given a name that is taken When Go refuses Then the refusal reaches the dialog and no switch is offered', async () => {
    fake.answer('WorkspaceListService.Create', () => Promise.reject(new Error('a workspace named Demo exists')))
    const after = vi.fn()
    newWorkspace(after)

    await expect(ui.dialog?.kind === 'prompt' ? ui.dialog.done('Demo', '', '') : Promise.resolve()).rejects.toThrow('a workspace named Demo exists')

    expect(after).not.toHaveBeenCalled()
  })
})
