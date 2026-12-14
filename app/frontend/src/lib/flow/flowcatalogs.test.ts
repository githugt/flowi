import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const choice = { group: 'Calls', name: 'Request', description: 'Send a request', type: 'request', mode: '' }

describe('flowCatalogs', () => {
  beforeEach(() => {
    fake.reset()
    vi.resetModules()
  })

  // Before: the step list rode on every flow view, so each edit sent it again.
  it('asks Go once however many flows are opened', async () => {
    fake.answer('FlowService.Catalogs', () => ({ palette: [{ type: 'request', group: 'Calls', summary: '' }], steps: [choice] }))
    const { flowCatalogs } = await import('./flowcatalogs.svelte')

    await flowCatalogs.load()
    await flowCatalogs.load()

    expect(fake.callsTo('FlowService.Catalogs')).toHaveLength(1)
    expect(flowCatalogs.steps).toEqual([choice])
    expect(flowCatalogs.palette).toHaveLength(1)
  })

  it('asks again after a failed ask', async () => {
    let n = 0
    fake.answer('FlowService.Catalogs', () => {
      if (++n === 1) throw new Error('not yet')
      return { palette: [], steps: [choice] }
    })
    const { flowCatalogs } = await import('./flowcatalogs.svelte')

    await flowCatalogs.load()
    const first = flowCatalogs.steps.length
    await flowCatalogs.load()

    expect(first).toBe(0)
    expect(flowCatalogs.steps).toEqual([choice])
  })
})
