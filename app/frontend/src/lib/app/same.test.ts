import { describe, expect, it, vi } from 'vitest'
import { sameData, sameRaw } from './same'

describe('sameData', () => {
  it('should be true for an equal copy, however deep', () => {
    // Before: an event with unchanged content replaced the state and woke every derived value that read it.
    const held = { node: 'a', steps: [{ id: 's1', ok: true }], run: null }

    expect(sameData(held, JSON.parse(JSON.stringify(held)))).toBe(true)
  })

  it('should be false when any value differs', () => {
    expect(sameData({ steps: [{ id: 's1', ok: true }] }, { steps: [{ id: 's1', ok: false }] })).toBe(false)
    expect(sameData({ a: 1 }, { a: 1, b: 2 })).toBe(false)
    expect(sameData([1, 2], [2, 1])).toBe(false)
  })

  it('should be false for nothing held yet, and true for the very same object', () => {
    const v = { a: 1 }

    expect(sameData(undefined, v)).toBe(false)
    expect(sameData(null, v)).toBe(false)
    expect(sameData(v, v)).toBe(true)
  })

  it('should count a value JSON cannot hold as changed', () => {
    const loop: Record<string, unknown> = {}
    loop.self = loop

    expect(sameData(loop, { self: 1 })).toBe(false)
  })

  it('should guard the workspace, panels, flow, environment and history events', async () => {
    const src = (await import('./app.svelte?raw')).default as string

    for (const guard of ['sameRaw(this.tree, data)', 'sameRaw(this.panels, data)', 'sameData(this.flows[v.node], v)', 'sameData(this.envs[v.node], v)', 'sameData(this.history[node], runs)']) {
      expect(src).toContain(guard)
    }
  })
})

describe('sameRaw', () => {
  it('should say equal copies are the same and different ones are not', () => {
    const held = { roots: [{ id: 'a' }] }

    expect(sameRaw(held, { roots: [{ id: 'a' }] })).toBe(true)
    expect(sameRaw(held, { roots: [{ id: 'b' }] })).toBe(false)
    expect(sameRaw(null, held)).toBe(false)
    expect(sameRaw(held, held)).toBe(true)
  })

  it('should stringify the held value once, however many events compare against it', () => {
    const held = { roots: [{ id: 'a' }] }
    const spy = vi.spyOn(JSON, 'stringify')

    for (let i = 0; i < 5; i++) sameRaw(held, held)
    sameRaw(held, { roots: [{ id: 'a' }] })
    sameRaw(held, { roots: [{ id: 'a' }] })
    const calls = spy.mock.calls.filter(([v]) => v === held).length
    spy.mockRestore()

    expect(calls).toBe(1)
  })
})
