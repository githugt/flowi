import { describe, expect, it } from 'vitest'
import { INTRO_MS, iconIn, takeIntro, transformOnto } from './intro'
import film from '../../components/screens/welcome-intro.svg?raw'

// Before: the Welcome screen had no opening film.
const store = () => {
  const kept = new Map<string, string>()
  return { getItem: (k: string) => kept.get(k) ?? null, setItem: (k: string, v: string) => void kept.set(k, v) }
}

describe('the welcome film', () => {
  it('plays once in a run of the app', () => {
    const seen = store()

    const first = takeIntro({ dataset: {} }, false, seen)
    const second = takeIntro({ dataset: {} }, false, seen)

    expect([first, second]).toEqual([true, false])
  })

  it('does not play with animations off or reduced motion', () => {
    const off = takeIntro({ dataset: { animations: 'off' } }, false, store())
    const reduced = takeIntro({ dataset: {} }, true, store())

    expect([off, reduced]).toEqual([false, false])
  })

  it('is as long as the screen waits for it, and runs only once', () => {
    const lengths = [...film.matchAll(/ dur="([\d.]+)s"/g)].map((m) => Number(m[1]) * 1000)

    expect(lengths.length).toBeGreaterThan(0)
    expect(new Set(lengths)).toEqual(new Set([INTRO_MS]))
    expect(film).not.toContain('repeatCount="indefinite"')
  })

  it('hands its icon over to the logo at the top', () => {
    const from = iconIn({ left: 0, top: 100, width: 600, height: 250 })

    const transform = transformOnto(from, { left: 272, top: 20, width: 56, height: 56 })

    expect(from).toEqual({ left: 250, top: 175, width: 100, height: 100 })
    expect(transform).toBe(`translate(0px, 177px) scale(${100 / 56})`)
  })
})
