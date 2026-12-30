// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { modal } from './modal'

// Before: a long dialog whose first control was Close opened scrolled to its end.
describe('the first focus of a dialog', () => {
  it('moves focus in without scrolling to it', () => {
    vi.useFakeTimers()
    document.body.innerHTML = '<div><div role="dialog"><p>long text</p><button>Close</button></div></div>'
    const button = document.querySelector('button')!
    button.getClientRects = () => [{}] as never
    const focus = vi.spyOn(button, 'focus')

    const action = modal(document.body.firstElementChild as HTMLElement)
    vi.runAllTimers()

    expect(focus).toHaveBeenCalledWith({ preventScroll: true })
    action.destroy()
    vi.useRealTimers()
  })
})
