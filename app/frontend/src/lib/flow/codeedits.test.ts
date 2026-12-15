import { describe, expect, it } from 'vitest'
import { codeEdits } from './codeedits.svelte'

describe('codeEdits', () => {
  it('should know a flow has typed code until it is cleared', () => {
    codeEdits.set('f:a', async () => true)

    expect(codeEdits.has('f:a')).toBe(true)
    expect(codeEdits.has('f:b')).toBe(false)

    codeEdits.set('f:a', null)

    expect(codeEdits.has('f:a')).toBe(false)
  })

  it('should apply the typed code when asked to settle, and report whether it applied', async () => {
    let applied = 0
    codeEdits.set('f:ok', async () => (applied++, true))
    codeEdits.set('f:bad', async () => false)

    expect(await codeEdits.settle('f:ok')).toBe(true)
    expect(applied).toBe(1)
    expect(await codeEdits.settle('f:bad')).toBe(false)
  })

  it('should have nothing to apply for a flow with no typed code', async () => {
    expect(await codeEdits.settle('f:none')).toBe(true)
  })
})
