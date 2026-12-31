// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { createRawSnippet } from 'svelte'
import { afterEach, describe, expect, it } from 'vitest'
import Explainer from './Explainer.svelte'

const children = createRawSnippet(() => ({ render: () => '<p>Tiles</p>' }))
const details = () => screen.getByText('How it works').closest('details')!

afterEach(() => (cleanup(), localStorage.clear()))

describe('Explainer', () => {
  // Before: the tiles of Ledger and Schedules could not be folded away.
  it('is open on an empty page and folded on one with something on it', () => {
    render(Explainer, { name: 'a', title: 'How it works', empty: true, children })
    expect(details().open).toBe(true)
    cleanup()
    render(Explainer, { name: 'a', title: 'How it works', empty: false, children })
    expect(details().open).toBe(false)
  })

  it('keeps what the person chose', async () => {
    render(Explainer, { name: 'a', title: 'How it works', children })
    await fireEvent.click(screen.getByText('How it works').closest('summary')!)
    cleanup()
    render(Explainer, { name: 'a', title: 'How it works', children })
    expect(details().open).toBe(true)
  })
})
