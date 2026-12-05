import { describe, expect, it } from 'vitest'
import { expectedMs, isPhase, noteSendTime, PHASES, phaseFill, phasesEnd, phaseWords, sendFill } from './sendline'

describe('sendFill', () => {
  it('starts empty', () => {
    expect(sendFill(0, 500)).toBe(0)
    expect(sendFill(0)).toBe(0)
  })

  it('fills in proportion to how long the request usually takes', () => {
    expect(sendFill(250, 1000)).toBeCloseTo(0.25)
    expect(sendFill(500, 1000)).toBeCloseTo(0.5)
  })

  it('waits just short of the end when the send takes longer than usual, and never says it is done', () => {
    // Before: there was no line; a slow send looked like a dead one. The line must not claim to be done either.
    const late = [1000, 1500, 5000, 120000].map((ms) => sendFill(ms, 1000))

    for (const f of late) {
      expect(f).toBeGreaterThan(0.9)
      expect(f).toBeLessThan(1)
    }
  })

  it('never goes back as time passes', () => {
    let last = -1
    for (let ms = 0; ms <= 20000; ms += 37) {
      const f = sendFill(ms, 2000)

      expect(f).toBeGreaterThanOrEqual(last)
      last = f
    }
  })

  it('eases toward the end without an expectation, and never reaches it', () => {
    expect(sendFill(800)).toBeGreaterThan(0.4)
    expect(sendFill(800)).toBeLessThan(0.5)
    expect(sendFill(600000)).toBeLessThan(1)
    expect(sendFill(2000)).toBeGreaterThan(sendFill(800))
  })

  it('treats a missing or zero expectation as unknown, and a negative time as zero', () => {
    expect(sendFill(800, 0)).toBe(sendFill(800))
    expect(sendFill(-5, 100)).toBe(0)
  })
})

describe('phasesEnd', () => {
  it('is where the last phase ends, counting gaps between phases', () => {
    expect(phasesEnd([{ startMs: 0, ms: 5 }, { startMs: 5, ms: 20 }, { startMs: 40, ms: 100 }])).toBe(140)
  })

  it('is 0 without phases', () => expect(phasesEnd([])).toBe(0))
})

describe('expectedMs', () => {
  it('is what the last answered send of the request took', () => {
    noteSendTime('r:a', 640)

    expect(expectedMs('r:a', [{ startMs: 0, ms: 90 }])).toBe(640)
  })

  it('falls back to the total of the response on screen, then to unknown', () => {
    expect(expectedMs('r:never-sent', [{ startMs: 0, ms: 90 }])).toBe(90)
    expect(expectedMs('r:never-sent')).toBeUndefined()
  })

  it('ignores a time that is not a time', () => {
    noteSendTime('r:b', 0)
    noteSendTime('r:b', -3)

    expect(expectedMs('r:b')).toBeUndefined()
  })
})

describe('phaseFill', () => {
  it('keeps to the part of the line the stage owns, whatever the clock says', () => {
    // Before: the line followed the clock alone, so a request still connecting could show as nearly done.
    expect(phaseFill('connect', 5000, 1000)).toBeCloseTo(0.24)
    expect(phaseFill('waiting', 0, 1000)).toBeCloseTo(0.36)
    expect(phaseFill('receiving', 0, 1000)).toBeGreaterThanOrEqual(0.88)
  })

  it('moves with the clock inside the stage', () => {
    expect(phaseFill('waiting', 500, 1000)).toBeCloseTo(0.5)
  })

  it('never goes back from one stage to the next, however fast or slow each was', () => {
    for (const [usual, times] of [
      [1000, [0, 20, 60, 90, 400, 900, 5000]],
      [undefined, [0, 20, 60, 90, 400, 900, 5000]],
    ] as const) {
      let last = -1
      PHASES.forEach((phase, i) => {
        const f = phaseFill(phase, times[Math.min(i * 2, times.length - 1)], usual)

        expect(f).toBeGreaterThanOrEqual(last)
        last = f
      })
    }
  })

  it('never says done', () => {
    expect(phaseFill('receiving', 600000, 1000)).toBeLessThan(1)
  })
})

describe('the stages', () => {
  it('knows the stages Go reports and nothing else', () => {
    expect(PHASES.every((p) => isPhase(p) && phaseWords[p])).toBe(true)
    expect(isPhase('')).toBe(false)
    expect(isPhase(undefined)).toBe(false)
    expect(isPhase('sending')).toBe(false)
  })
})
