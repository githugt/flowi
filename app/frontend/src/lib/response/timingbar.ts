// The bar under the response's status: where the time of the send went, one segment to a phase, so a slow send is seen to
// be slow in the connection, in the server or in the download without opening the Timing tab.

export interface Phase {
  name: string
  startMs: number
  ms: number
}

export interface Segment {
  name: string
  ms: number
  /** Share of the bar, in percent. */
  pct: number
  /** Which colour: the connection (DNS, connect, TLS), the server's wait, or the download. */
  kind: 'setup' | 'wait' | 'download'
  /** "server 36 ms" */
  label: string
}

// A phase that took a sliver of the time still gets a segment this wide, so it can be seen and hovered.
const MIN_PCT = 1.5

// The words under the bar: short, where the phase names of the Timing tab are the protocol's.
const WORDS: Record<string, string> = { DNS: 'DNS', Connect: 'connect', TLS: 'TLS', Waiting: 'server', Download: 'download', Query: 'query', Fetch: 'fetch rows', Call: 'call' }

/** The short word for a phase: "server" for Waiting, "fetch rows" for a data query's Fetch. */
export const phaseWord = (name: string): string => WORDS[name] ?? name.toLowerCase()

/** "4 ms", "0.4 ms", "1.2 s": a phase's time, with the unit that reads best. */
export function phaseTime(ms: number): string {
  if (ms >= 1000) return `${(ms / 1000).toFixed(ms >= 10000 ? 0 : 1)} s`
  if (ms >= 10) return `${Math.round(ms)} ms`
  return `${ms.toFixed(1)} ms`
}

/** Which colour a phase is drawn in, in the bar, its legend and the Timing tab: the connection, the server's work, or the download. */
export function kindOf(name: string): Segment['kind'] {
  if (name === 'Waiting' || name === 'Query' || name === 'Call') return 'wait'
  if (name === 'Download' || name === 'Fetch') return 'download'
  return 'setup'
}

/**
 * The segments of the bar, in order. Widths are shares of the phases' total (not of the send's, so a gap between phases
 * does not leave the bar short), and none is narrower than MIN_PCT: the wider ones give up that much between them.
 * Empty when there is nothing to draw: no phases, or a send that took no time.
 */
export function timingSegments(phases: Phase[]): Segment[] {
  const sum = phases.reduce((n, p) => n + Math.max(p.ms, 0), 0)
  if (!phases.length || sum <= 0) return []
  const raw = phases.map((p) => (Math.max(p.ms, 0) / sum) * 100)
  const small = raw.filter((x) => x < MIN_PCT).length
  const spare = raw.reduce((n, x) => n + (x < MIN_PCT ? 0 : x), 0)
  const scale = spare > 0 ? (100 - small * MIN_PCT) / spare : 1
  return phases.map((p, i) => ({
    name: p.name,
    ms: p.ms,
    pct: raw[i] < MIN_PCT ? MIN_PCT : raw[i] * scale,
    kind: kindOf(p.name),
    label: `${phaseWord(p.name)} ${phaseTime(p.ms)}`,
  }))
}
