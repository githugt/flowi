import { describe, expect, it } from 'vitest'
import { INTRO_MS, iconIn, takeIntro, transformOnto } from './intro'
import film from '../../components/screens/welcome-intro.svg?raw'
import readme from '../../../../docs/images/flowi-intro.svg?raw'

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

  // Before: the film was timed by SMIL durations that all matched; the print one rows on, so its ending is what counts.
  it('has its icon at rest at the moment the screen takes it over', () => {
    const [, lasts, after] = film.match(/animation:handover ([\d.]+)s \S+ ([\d.]+)s/) ?? []
    const [, x, y, scale] = film.match(/@keyframes handover\{[^@]*100%\{transform:translate\(([\d.]+)px,([\d.]+)px\) scale\(([\d.]+)\)/) ?? []
    const box = iconIn({ left: 0, top: 0, width: 1200, height: 500 })

    expect(Math.round((Number(lasts) + Number(after)) * 1000)).toBe(INTRO_MS)
    expect([Number(x), Number(y), Number(scale) * 100]).toEqual([box.left, box.top, box.width])
  })

  // Before: the paddlers rowed for some ten seconds here, and for ever in the README.
  it('is short, and nothing in it or in the README drawing runs for ever', () => {
    expect(INTRO_MS).toBeLessThanOrEqual(6000)
    for (const drawing of [film, readme]) {
      expect(drawing).not.toContain('infinite')
      expect(drawing).not.toContain('indefinite')
    }
  })

  // Before: the print film began with the boat already drawn; the icon turning into it had been lost.
  it('starts from the icon, in the same place, and draws its f out into the boat', () => {
    for (const drawing of [film, readme]) {
      expect(drawing).toContain('<rect x="500" y="150" width="200" height="200" rx="44.8"')
      expect(drawing).toContain('<animate attributeName="d" begin=')
    }
  })

  it('hands its icon over to the logo at the top', () => {
    const from = iconIn({ left: 0, top: 100, width: 600, height: 250 })

    const transform = transformOnto(from, { left: 272, top: 20, width: 56, height: 56 })

    expect(from).toEqual({ left: 250, top: 175, width: 100, height: 100 })
    expect(transform).toBe(`translate(0px, 177px) scale(${100 / 56})`)
  })
})
