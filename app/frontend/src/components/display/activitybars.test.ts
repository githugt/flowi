import { describe, expect, it } from 'vitest'
import bars from './ActivityBars.svelte?raw'

describe('ActivityBars', () => {
  it('is a list that says each bar in words, not one image', () => {
    // Before: the row was one role="img" with one label, and what each bar was sat in a hover title only.
    expect(bars).not.toContain('role="img"')
    expect(bars).toContain('<ul class="bars" aria-label={label}>')
    expect(bars).toContain('<span class="sr-only">{m.title}</span>')
  })
})
