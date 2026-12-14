// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AWAY_AFTER_MS, BEAT_MS, forgetEarlierVisits, previousVisit, startVisitTracking, wasAway, workspaceKey } from './lastvisit'

beforeEach(() => {
  localStorage.clear()
  forgetEarlierVisits()
  vi.useFakeTimers()
})
afterEach(() => vi.useRealTimers())

describe('last visit', () => {
  it('names a workspace by its folder, else its name', () => {
    expect(workspaceKey({ folder: '/w/shop', name: 'Shop' })).toBe('/w/shop')
    expect(workspaceKey({ folder: '', name: 'Shop' })).toBe('Shop')
    expect(workspaceKey(null)).toBe('')
  })

  it('has no earlier visit the first time, and writes this one', () => {
    const stop = startVisitTracking('/w/shop', () => 1_000)

    expect(previousVisit('/w/shop')).toBeNull()
    expect(localStorage.getItem('flowi.home.lastvisit:/w/shop')).toBe('1000')
    stop()
  })

  it('reads the earlier moment before this window writes its own over it', () => {
    // Before: a page that wrote "now" on load could never say how long the person had been away.
    localStorage.setItem('flowi.home.lastvisit:/w/shop', '5000')

    const stop = startVisitTracking('/w/shop', () => 9_000_000)

    expect(previousVisit('/w/shop')).toBe(5000)
    expect(localStorage.getItem('flowi.home.lastvisit:/w/shop')).toBe('9000000')
    stop()
  })

  it('keeps each workspace apart', () => {
    localStorage.setItem('flowi.home.lastvisit:a', '10')
    localStorage.setItem('flowi.home.lastvisit:b', '20')

    expect([previousVisit('a'), previousVisit('b'), previousVisit('c')]).toEqual([10, 20, null])
  })

  it('writes every minute while the window is open and stops when told', () => {
    let t = 1
    const stop = startVisitTracking('w', () => t)
    t = 2
    vi.advanceTimersByTime(BEAT_MS)
    const kept = localStorage.getItem('flowi.home.lastvisit:w')
    stop()
    t = 3
    vi.advanceTimersByTime(BEAT_MS * 2)

    expect(kept).toBe('2')
    expect(localStorage.getItem('flowi.home.lastvisit:w')).toBe('2')
  })

  it('writes when the page is hidden', () => {
    let t = 1
    const stop = startVisitTracking('w', () => t)
    t = 7
    Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true })
    document.dispatchEvent(new Event('visibilitychange'))
    Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true })

    expect(localStorage.getItem('flowi.home.lastvisit:w')).toBe('7')
    stop()
  })

  it('ignores a damaged value and survives blocked storage', () => {
    localStorage.setItem('flowi.home.lastvisit:w', 'not a number')
    expect(previousVisit('w')).toBeNull()

    forgetEarlierVisits()
    const spy = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    expect(previousVisit('w')).toBeNull()
    spy.mockRestore()
  })

  it('counts a gap as away only from ten minutes', () => {
    expect(wasAway(null, 1e9)).toBe(false)
    expect(wasAway(1000, 1000 + AWAY_AFTER_MS - 1)).toBe(false)
    expect(wasAway(1000, 1000 + AWAY_AFTER_MS)).toBe(true)
  })
})
