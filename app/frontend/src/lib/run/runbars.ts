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

/** How many bars the card's foot has room for: the latest runs. */
export const FOOT_BARS = 12

/** What a step usually takes: the median of the runs before the last, or 0 with fewer than three of them to go by. */
export function usualMs(bars: RunBar[]): number {
  const before = bars.slice(0, -1).filter((b) => !b.failed).map((b) => b.ms).sort((a, b) => a - b)
  if (before.length < 3) return 0
  const mid = before.length >> 1
  return before.length % 2 ? before[mid] : Math.round((before[mid - 1] + before[mid]) / 2)
}

export type FootState = 'none' | 'ok' | 'failed' | 'slow'

/** How the latest run stands: it failed, it took at least twice as long as usual (and 50 ms more), or it is as usual. */
export function footState(bars: RunBar[]): FootState {
  const last = bars[bars.length - 1]
  if (!last) return 'none'
  if (last.failed) return 'failed'
  const usual = usualMs(bars)
  return usual > 0 && last.ms >= usual * 2 && last.ms - usual >= 50 ? 'slow' : 'ok'
}

/** The foot in words, for its tooltip and a screen reader: the bars' sentence and what the last run was against the usual. */
export function footLabel(bars: RunBar[]): string {
  const last = bars[bars.length - 1]
  const usual = usualMs(bars)
  const state = footState(bars)
  const tail = state === 'slow' ? `. The last took ${last.took}, longer than the usual ${usual} ms` : state === 'failed' ? '. The last one failed' : ''
  return barsLabel(bars) + tail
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
