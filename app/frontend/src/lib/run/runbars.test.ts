import { describe, expect, it } from 'vitest'
import { barHeights, barsLabel, resultParts, type RunBar } from './runbars'

const bar = (ms: number, failed = false): RunBar => ({ status: failed ? 'failed' : 'passed', failed, ms, took: `${ms}ms` })

describe('saved runs as bars', () => {
  // Before: the runs were a line of ticks and crosses, which said nothing of how long each took.
  it('is as tall as its time against the longest, and never too short to see', () => {
    const heights = barHeights([bar(1000), bar(500), bar(1)])

    expect(heights).toEqual([1, 0.5, 0.3])
  })

  it('says in words how many failed', () => {
    expect(barsLabel([bar(1), bar(2, true)])).toBe('The last 2 runs, oldest first: 1 failed')
    expect(barsLabel([bar(1)])).toBe('The last run, oldest first: none failed')
  })
})

describe('the result on a step card', () => {
  // Before: the status code and the time were one muted line, so a 500 read like a 200.
  it('tones the code by how the answer went and mutes the time', () => {
    const parts = resultParts('failed · 500 · 1.2s')

    expect(parts.map((p) => [p.text, p.tone])).toEqual([['failed', ''], ['500', 'bad'], ['1.2s', 'muted']])
    expect(resultParts('200 · 44 B · 142ms').map((p) => p.tone)).toEqual(['ok', 'muted', 'muted'])
  })
})
