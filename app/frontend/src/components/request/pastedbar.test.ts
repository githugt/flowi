// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { RequestView } from '$lib/app/types'
import PastedBar from './PastedBar.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const view = (pasted: object) => ({ node: 'r:1', pasted: { names: ['password'], env: 'demo', offer: '', save: 'Save as secret', other: '', ask: '', ...pasted } }) as unknown as RequestView

beforeEach(() => fake.reset())
afterEach(cleanup)

// Before: a pasted password became "(redacted)" in the request and was sent as the password.
describe('the offer to save a pasted secret', () => {
  it('Given a selected environment When Save as secret is pressed Then it is saved there without sending', async () => {
    render(PastedBar, { view: view({ offer: 'This looks like a password. Save it as a secret in demo?' }) })

    await fireEvent.click(screen.getByRole('button', { name: 'Save as secret' }))

    expect(fake.callsTo('RequestService.SavePasted')).toEqual([['r:1', '', false]])
  })

  it('Given no environment When Save as secret is pressed Then one is named before it is saved', async () => {
    render(PastedBar, { view: view({ env: '', offer: 'This looks like a password. Save it as a secret?' }) })

    await fireEvent.click(screen.getByRole('button', { name: 'Save as secret' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Create and save' }))

    expect(fake.callsTo('RequestService.SavePasted')).toEqual([['r:1', 'local', false]])
  })

  // Before: once the offer was closed nothing said the value was held and unsaved.
  it('Given a closed offer When the request still reads the held value Then a line says so and can save it', async () => {
    render(PastedBar, { view: view({ held: 'password is held until Flowi closes, and is not saved.' }) })

    await fireEvent.click(screen.getByRole('button', { name: 'Save as secret' }))

    expect(screen.getByTestId('pasted-held').textContent).toContain('not saved')
    expect(fake.callsTo('RequestService.SavePasted')).toEqual([['r:1', '', false]])
  })

  it('Given a send that asks When Send without saving is chosen Then it sends and shows no value', async () => {
    render(PastedBar, { view: view({ ask: 'password is not saved yet' }) })
    const masked = screen.getByRole('dialog').textContent

    await fireEvent.click(screen.getByRole('button', { name: 'Send without saving' }))

    expect(masked).toContain('••••')
    expect(fake.callsTo('RequestService.SendWithoutSaving')).toEqual([['r:1']])
    expect(fake.callsTo('RequestService.RevealPasted')).toHaveLength(0)
  })
})
