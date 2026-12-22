// What a saved run, of a flow or of one step, looks like as a bar, and how a step's result line is read for its card.

/** One run as a bar (the "flowhistory" event): how it ended and how long it took. */
export type RunBar = { status: string; failed: boolean; ms: number; took: string }

/** A bar never gets so short that it cannot be seen or pointed at. */
const LEAST = 0.3

/** How tall each bar is, from 0 to 1: its time against the longest of them. */
export function barHeights(bars: RunBar[]): number[] {
  const most = Math.max(1, ...bars.map((b) => b.ms))
  return bars.map((b) => Math.max(LEAST, b.ms / most))
}

/** What the bars say in words, for a reader that cannot see them. */
export function barsLabel(bars: RunBar[]): string {
  const failed = bars.filter((b) => b.failed).length
  return `The last ${bars.length === 1 ? 'run' : `${bars.length} runs`}, oldest first: ${failed ? `${failed} failed` : 'none failed'}`
}

export type ResultPart = { text: string; tone: '' | 'ok' | 'bad' | 'muted' }

// A time ("142ms", "1m2s") or a size ("44 B"): what is read after how it went.
const ASIDE = /^((\d+(\.\d+)?(µs|ms|s|m|h))+|[\d.]+ ?([kKMG]i?)?B)$/

/** A step's result line ("failed · 500 · 1.2s") in parts, so the answer's code stands out and the time steps back. */
export function resultParts(line: string): ResultPart[] {
  return line.split(' · ').map((text) => {
    if (/^\d{3}$/.test(text)) return { text, tone: text < '400' ? 'ok' : 'bad' }
    return { text, tone: ASIDE.test(text) ? 'muted' : '' }
  })
}
