// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { installPress, PRESS_HOLD_MS } from './press'

// Before: a quick click on a main button showed for a frame or two.
describe('the press of a key button', () => {
  let off: () => void
  let key: HTMLButtonElement
  const pointer = (type: string, on: EventTarget) => on.dispatchEvent(new PointerEvent(type, { bubbles: true, button: 0 }))

  beforeEach(() => {
    vi.useFakeTimers()
    document.body.innerHTML = '<button class="key">Go</button><p>elsewhere</p>'
    key = document.querySelector('button')!
    off = installPress(window)
  })
  afterEach(() => {
    off()
    vi.useRealTimers()
  })

  it('stays down for a moment after a quick click, then springs back with a ring', () => {
    pointer('pointerdown', key)
    pointer('pointerup', key)
    const straightAway = key.className
    vi.advanceTimersByTime(PRESS_HOLD_MS)

    expect(straightAway).toBe('key key-down')
    expect(key.className).toBe('key key-ring')
  })

  it('gives no ring to a press let go somewhere else', () => {
    pointer('pointerdown', key)
    pointer('pointerup', document.querySelector('p')!)
    vi.advanceTimersByTime(PRESS_HOLD_MS)

    expect(key.className).toBe('key')
  })

  it('answers Enter as it answers a click', () => {
    key.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
    const down = key.classList.contains('key-down')
    key.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', bubbles: true }))
    vi.advanceTimersByTime(PRESS_HOLD_MS)

    expect(down).toBe(true)
    expect(key.className).toBe('key key-ring')
  })

  it('leaves a disabled button alone', () => {
    key.disabled = true

    pointer('pointerdown', key)

    expect(key.className).toBe('key')
  })
})

// Before: the plain button's hover outranked the filled ones', so a primary button turned grey under the pointer.
describe('the hover of a filled button', () => {
  it('is as specific as the plain one, so it keeps its colour', async () => {
    const button = (await import('../../components/ui/Button.svelte?raw')).default as string

    expect(button).toContain('.primary:not(:disabled):not(.loading):hover { background: var(--primary-fill); }')
    expect(button).toContain('.go:not(:disabled):not(.loading):hover { background: var(--send-fill); }')
  })
})
