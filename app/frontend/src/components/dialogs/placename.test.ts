// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { tick } from 'svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import PlaceDialog from './PlaceDialog.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  fake.answer('WorkspaceService.PlaceTargets', () => [{ row: 'c:drafts', label: 'Drafts', depth: 0 }])
  app.tree = null
})
afterEach(() => {
  cleanup()
  ui.place = null
})

describe('the name typed in the save dialog', () => {
  // Before: making a collection changed the tree, and the dialog set itself up again over what was typed.
  it('Given a typed name When the tree changes Then it stays', async () => {
    render(PlaceDialog)
    ui.place = { title: 'Save request', action: 'Save', tree: 'requests', name: { label: 'Name', initial: 'suggested' }, done: () => {} }
    const box = (await screen.findByRole('textbox', { name: 'Name' })) as HTMLInputElement
    await fireEvent.input(box, { target: { value: 'my-name' } })

    app.tree = { selected: 'dev' } as unknown as typeof app.tree
    await tick()

    expect(box.value).toBe('my-name')
  })
})
