// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'

const { copy } = vi.hoisted(() => ({ copy: vi.fn() }))
vi.mock('$lib/ui/clip', () => ({ copy }))
vi.mock('@wailsio/runtime', () => ({ Browser: { OpenURL: vi.fn() } }))
import CopyButton from './CopyButton.svelte'

afterEach(() => {
  cleanup()
  copy.mockReset()
})

describe('CopyButton', () => {
  it('copies the text and says Copied on itself, asking for no toast', async () => {
    // Before: every Copy button answered with a toast at the far corner of the window.
    copy.mockResolvedValue(true)
    const { container } = render(CopyButton, { text: 'curl x', what: 'the command' })

    await fireEvent.click(screen.getByRole('button'))

    expect(copy).toHaveBeenCalledWith('curl x', 'the command', '', true)
    await waitFor(() => expect(container.querySelector('.said.on')).toBeTruthy())
    expect(container.querySelector('.label.gone')).toBeTruthy()
  })

  it('stays as it was when the copy failed, which the toast reports', async () => {
    copy.mockResolvedValue(false)
    const { container } = render(CopyButton, { text: 'x' })

    await fireEvent.click(screen.getByRole('button'))

    await waitFor(() => expect(copy).toHaveBeenCalled())
    expect(container.querySelector('.said.on')).toBeNull()
  })

  it('keeps the name of the button the label, and lays both words in one cell so the width does not change', () => {
    const { container } = render(CopyButton, { text: 'x', label: 'Copy value' })

    expect(screen.getByRole('button').textContent).toContain('Copy value')
    expect(container.querySelector('.swap')).toBeTruthy()
  })
})
