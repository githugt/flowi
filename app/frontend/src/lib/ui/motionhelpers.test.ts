// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { leaveThen, tween } from './motion'

afterEach(() => document.documentElement.removeAttribute('style'))

describe('a tween', () => {
  it('goes straight to the end when there is no time, as with animations off', () => {
    const seen: number[] = []

    tween(0, (t) => t, (e) => seen.push(e))

    expect(seen).toEqual([1])
  })
})

describe('a row taken out by its button', () => {
  it('is removed at once when motion is off', () => {
    const done = vi.fn()

    leaveThen(document.createElement('div'), done)

    expect(done).toHaveBeenCalledOnce()
  })

  it('closes its room first, and a second press while it does is left alone', () => {
    document.documentElement.style.setProperty('--t-base', '180ms')
    const list = document.createElement('div')
    const [first, second] = [document.createElement('div'), document.createElement('div')]
    list.append(first, second)
    document.body.append(list)
    const animation = { onfinish: null as null | (() => void), cancel: vi.fn() }
    first.animate = second.animate = vi.fn(() => animation as unknown as Animation)
    const [one, two] = [vi.fn(), vi.fn()]

    leaveThen(first, one)
    leaveThen(second, two)

    expect(one).not.toHaveBeenCalled()
    animation.onfinish!()
    expect(one).toHaveBeenCalledOnce()
    expect(two).not.toHaveBeenCalled()
    list.remove()
  })
})
