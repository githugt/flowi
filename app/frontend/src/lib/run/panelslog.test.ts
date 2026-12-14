import { describe, expect, it } from 'vitest'
import { appendLog, capLog, MAX_LOG_LINES, MAX_LOG_SECTIONS } from './panelslog'
import type { LogLine, LogSection, Panels } from '$lib/app/types'

const line = (message: string): LogLine => ({ at: '', level: 'INFO', step: '-', message, tone: 'none', flow: '', stepId: '' })
const panels = (log: LogSection[], logSeq: number): Panels => ({ log, logSeq, problems: [], summary: '', history: [], opening: '' })

describe('appendLog', () => {
  // Before: every log line replaced the whole panels view, so a 5000-line log crossed the bridge per line.
  it('puts new lines behind the last section when the first has no title', () => {
    const held = panels([{ title: '── run', lines: [line('a')] }], 2)

    const next = appendLog(held, { from: 2, to: 4, sections: [{ title: '', lines: [line('b')] }, { title: '── next', lines: [line('c')] }] })

    expect(next?.logSeq).toBe(4)
    expect(next?.log.map((s) => [s.title, s.lines.map((l) => l.message)])).toEqual([['── run', ['a', 'b']], ['── next', ['c']]])
    expect(held.log[0].lines).toHaveLength(1) // the held view is not changed
  })

  it('starts a section when the log is empty', () => {
    const next = appendLog(panels([], 0), { from: 0, to: 1, sections: [{ title: '', lines: [line('x')] }] })

    expect(next?.log).toEqual([{ title: '', lines: [line('x')] }])
  })

  it('asks for the whole view when the lines do not follow on', () => {
    expect(appendLog(panels([], 5), { from: 7, to: 8, sections: [] })).toBeNull()
  })

  it('ignores lines it already holds', () => {
    const held = panels([], 5)

    expect(appendLog(held, { from: 3, to: 5, sections: [{ title: '', lines: [line('old')] }] })).toBe(held)
  })
})

describe('capLog', () => {
  it('keeps the newest 30 sections', () => {
    const log = Array.from({ length: 40 }, (_, i) => ({ title: `── ${i}`, lines: [line('x')] }))

    const out = capLog(log)

    expect(out).toHaveLength(MAX_LOG_SECTIONS)
    expect(out[0].title).toBe('── 10')
  })

  it('keeps 5000 lines, counting each title, and cuts the oldest section from the front', () => {
    const big = { title: '── big', lines: Array.from({ length: MAX_LOG_LINES - 1 }, (_, i) => line(`l${i}`)) }
    const log = [big, { title: '── b', lines: [line('p'), line('q')] }]

    const out = capLog(log)

    const count = out.reduce((n, s) => n + s.lines.length + (s.title ? 1 : 0), 0)
    expect(count).toBe(MAX_LOG_LINES)
    expect(out[0].title).toBe('') // its title line was cut, as Go's log cuts it
    expect(out[0].lines[0].message).toBe('l2')
    expect(out[1].lines.map((l) => l.message)).toEqual(['p', 'q'])
  })

  it('drops a whole oldest section that does not fit', () => {
    const log = [{ title: '── a', lines: [line('x')] }, { title: '── b', lines: Array.from({ length: MAX_LOG_LINES - 1 }, () => line('y')) }]

    const out = capLog(log)

    expect(out.map((s) => s.title)).toEqual(['── b'])
  })
})
