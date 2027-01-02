// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { RequestView } from '$lib/app/types'
import MissingBar from './MissingBar.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const view = { node: 'r:C1:R2', current: {} } as unknown as RequestView
const missing = (shared: boolean, keep = 'collection') => ({ environment: 'demo', vars: [{ expr: 'token', name: 'token', secret: false, from: { node: 'r:C1:R1', name: 'Login', shared, keep } }] })

beforeEach(() => fake.reset())
afterEach(cleanup)

// Before: the bar said only that the value was missing, and never that another request returns it.
describe('a missing value that another request returns', () => {
  it('Given a request that takes it for its own send When Keep it from is pressed Then that request keeps it and the next step is offered', async () => {
    fake.answer('RequestService.Missing', () => missing(false))
    fake.answer('RequestService.SetProducerKeep', () => '')
    render(MissingBar, { view })

    await fireEvent.click(await screen.findByRole('button', { name: 'Keep it from Login' }))
    await fireEvent.click(await screen.findByRole('button', { name: 'Send Login, then this' }))

    expect(fake.callsTo('RequestService.SetProducerKeep')).toEqual([['r:C1:R1', 'token', 'collection']])
    expect(fake.callsTo('RequestService.SendAfter')).toEqual([['r:C1:R1', 'r:C1:R2']])
  })

  // Before: a draft was never offered a request of another collection.
  it('Given a draft When Keep it from is pressed Then it is kept for every collection', async () => {
    fake.answer('RequestService.Missing', () => missing(false, 'global'))
    fake.answer('RequestService.SetProducerKeep', () => '')
    render(MissingBar, { view })

    await fireEvent.click(await screen.findByRole('button', { name: 'Keep it from Login' }))

    expect(fake.callsTo('RequestService.SetProducerKeep')).toEqual([['r:C1:R1', 'token', 'global']])
    expect(await screen.findByText(/for every collection until Flowi closes/)).toBeTruthy()
  })

  it('Given it was just kept When Undo is pressed Then it is put back as it was', async () => {
    fake.answer('RequestService.Missing', () => missing(false))
    fake.answer('RequestService.SetProducerKeep', () => '')
    render(MissingBar, { view })

    await fireEvent.click(await screen.findByRole('button', { name: 'Keep it from Login' }))
    await fireEvent.click(await screen.findByRole('button', { name: 'Undo' }))

    expect(fake.callsTo('RequestService.SetProducerKeep')[1]).toEqual(['r:C1:R1', 'token', ''])
    expect(await screen.findByRole('button', { name: 'Keep it from Login' })).toBeTruthy()
  })

  it('Given a request that already keeps it Then the bar offers to send that one first', async () => {
    fake.answer('RequestService.Missing', () => missing(true))

    render(MissingBar, { view })

    expect(await screen.findByRole('button', { name: 'Send Login, then this' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Keep it from Login' })).toBeNull()
  })

  // Before: one value was kept at a time, so a request missing two from Login took two rounds.
  it('Given two missing values from one request When Keep them from is pressed Then both are kept', async () => {
    const two = missing(false)
    two.vars.push({ ...two.vars[0], expr: 'subject', name: 'subject' })
    fake.answer('RequestService.Missing', () => two)
    fake.answer('RequestService.SetProducerKeep', () => '')
    render(MissingBar, { view })

    await fireEvent.click(await screen.findByRole('button', { name: 'Keep them from Login' }))
    await screen.findByRole('button', { name: 'Undo' })

    expect(fake.callsTo('RequestService.SetProducerKeep')).toEqual([['r:C1:R1', 'token', 'collection'], ['r:C1:R1', 'subject', 'collection']])
  })
})
