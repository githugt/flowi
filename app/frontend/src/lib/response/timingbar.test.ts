import { describe, expect, it } from 'vitest'
import { phaseTime, phaseWord, timingSegments } from './timingbar'
// @ts-ignore
import pane from '../../components/response/ResponsePane.svelte?raw'
// @ts-ignore
import sendline from '../../components/request/SendLine.svelte?raw'
// @ts-ignore
import editor from '../../components/request/RequestEditor.svelte?raw'

const phases = [
  { name: 'Connect', startMs: 0, ms: 4 },
  { name: 'TLS', startMs: 4, ms: 9 },
  { name: 'Waiting', startMs: 13, ms: 36 },
  { name: 'Download', startMs: 49, ms: 23 },
]

describe('timingSegments', () => {
  it('gives each phase its share of the bar, in order, and words that the key can print', () => {
    const got = timingSegments(phases)
    expect(got.map((s) => s.name)).toEqual(['Connect', 'TLS', 'Waiting', 'Download'])
    expect(got.map((s) => s.kind)).toEqual(['setup', 'setup', 'wait', 'download'])
    expect(got.map((s) => s.label)).toEqual(['connect 4.0 ms', 'TLS 9.0 ms', 'server 36 ms', 'download 23 ms'])
    expect(got.reduce((n, s) => n + s.pct, 0)).toBeCloseTo(100)
    expect(got[2].pct).toBeGreaterThan(got[3].pct)
  })

  it('keeps a sliver visible without letting the bar run past its end', () => {
    const got = timingSegments([{ name: 'DNS', startMs: 0, ms: 0.1 }, { name: 'Waiting', startMs: 0.1, ms: 500 }])
    expect(got[0].pct).toBe(1.5)
    expect(got.reduce((n, s) => n + s.pct, 0)).toBeCloseTo(100)
  })

  it('draws nothing when there is nothing to draw', () => {
    expect(timingSegments([])).toEqual([])
    expect(timingSegments([{ name: 'Waiting', startMs: 0, ms: 0 }])).toEqual([])
  })

  it('writes a phase time in the unit that reads best', () => {
    expect([0.4, 4, 36.4, 999, 1240, 12000].map(phaseTime)).toEqual(['0.4 ms', '4.0 ms', '36 ms', '999 ms', '1.2 s', '12 s'])
  })
})

describe('the phases of data queries and calls', () => {
  it('colours a query like the wait and the rows read like the download, and a call like the wait', () => {
    const got = timingSegments([
      { name: 'Connect', startMs: 0, ms: 4 },
      { name: 'Query', startMs: 4, ms: 10 },
      { name: 'Fetch', startMs: 14, ms: 6 },
    ])

    expect(got.map((g) => g.kind)).toEqual(['setup', 'wait', 'download'])
    expect(got.map((g) => g.label)).toEqual(['connect 4.0 ms', 'query 10 ms', 'fetch rows 6.0 ms'])
    expect(phaseWord('Call')).toBe('call')
    expect(timingSegments([{ name: 'Call', startMs: 0, ms: 90 }])[0].kind).toBe('wait')
  })
})

describe('the response strip', () => {
  // Before: "HTTP/2 · br 3.0 KB → 40.3 KB" in one pill; now the protocol and the time stay, the compression opens the rest.
  it('keeps the time and protocol, opens the rest from the compression, and has no bar of its own', () => {
    expect(pane).toContain('r.detail.encoding || r.size')
    expect(pane).toContain('<Popover')
    expect(pane).not.toContain('class="timing"')
    expect(pane).not.toContain('class="tkey"')
    expect(pane).not.toContain('FACTS_HELP')
  })

  // Before: the bar and a key of every phase took two rows of the response pane, and the loader under the address faded to nothing.
  it('draws the bar where the loader ran, in the Advanced view only, and opens its figures from the time itself', () => {
    expect(sendline).toContain('{#if showResult && !running && segments.length}')
    expect(sendline).toContain('timingSegments(phases)')
    expect(editor).toContain('showResult={app.advanced}')
    expect(pane).toContain('{#if r.took && app.advanced && timing.length}')
    expect(pane).toContain('aria-label="Where the time went: {r.took}"')
    expect(pane).not.toContain('<IconButton icon="info"')
    expect(pane).not.toContain('<IconButton icon="globe"')
    expect(pane).toContain('{#if app.advanced && r.detail.proto && netSections.length}')
    expect(pane).toContain("pickedTab = 'timing'")
  })
})

describe('the Timing tab', () => {
  it('draws each phase in the colour of its place in the bar and its legend', () => {
    expect(pane).toContain('<div class="bar2 {kindOf(p.name)}"')
    for (const [kind, token] of [['setup', 'data'], ['wait', 'info'], ['download', 'ok']]) {
      expect(pane).toContain(`.bar2.${kind} { background: var(--${token}); }`)
      expect(pane).toContain(`.pdot.${kind} { background: var(--${token}); }`)
    }
  })
})
