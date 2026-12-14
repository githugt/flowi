import { describe, expect, it } from 'vitest'
import bridge from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/index.js?raw'
import { SERVICE_NAMES } from './fakewails'

describe('the fake Go of the tests', () => {
  it('names every service the bindings export', () => {
    // Before: five services added since (CIService, ConnectionsService, ExamplesService, GitService, RunnerService)
    // were missing, so a component test of one of them saw no service at all and could not be written.
    const exported = [...bridge.matchAll(/^(?:import|export) \* as (\w+)/gm)].map((m) => m[1]).sort()

    expect([...SERVICE_NAMES].sort()).toEqual(exported)
  })
})
