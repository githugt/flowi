import { describe, expect, it } from 'vitest'
import { keyRows } from './footerkeys'

describe('keyRows', () => {
  it('gives equal rows distinct keys and keeps a row key when rows are added before it', () => {
    const a = keyRows(['x', 'y', 'x'], (r) => r)
    expect(new Set(a.map((k) => k.key)).size).toBe(3)

    const b = keyRows(['w', 'x', 'y', 'x'], (r) => r)
    expect(b.slice(1).map((k) => k.key)).toEqual(a.map((k) => k.key))
  })
})
