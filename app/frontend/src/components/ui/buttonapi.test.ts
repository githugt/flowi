import { describe, expect, it } from 'vitest'
import button from './Button.svelte?raw'
import iconButton from './IconButton.svelte?raw'
import matrix from '../request/RequestMatrix.svelte?raw'

describe('button API', () => {
  it('has loading and pressed, a spinner that keeps the label, and no click while loading', () => {
    // Before: no loading, icon-only or pressed form: "Sending…" was plain text and every screen did its own.
    expect(button).toContain('loading?: boolean')
    expect(button).toContain('pressed?: boolean')
    expect(button).toContain('aria-busy={loading || undefined}')
    // Before: loading set `disabled`, which drops the keyboard focus; it is aria-disabled with a click guard now.
    expect(button).toContain('aria-disabled={loading || undefined}')
    expect(button).toContain('if (loading) {')
    expect(button).not.toContain('disabled={rest.disabled || loading}')
    expect(button).toContain('class="spin"')
    expect(button).toContain('aria-pressed={pressed}')
  })

  // Before: `class:danger` was false for variant="danger" and switched the class off again, so a confirm that said
  // Delete or Remove was never drawn in the danger colour.
  it('draws variant="danger" in the danger colour, not only the danger modifier', () => {
    expect(button).toContain("class:danger={danger || variant === 'danger'}")
  })

  it('has an icon-only button whose label cannot be left out', () => {
    expect(iconButton).toContain('label: string')
    expect(iconButton).not.toContain('label?:')
  })

  it('is used for the matrix Run while it sends', () => {
    expect(matrix).toContain('loading={busy}')
  })
})
