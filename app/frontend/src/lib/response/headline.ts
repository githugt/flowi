// The response's headline: the status as the largest thing in the pane, with a few figures beside it.
import { statusTone, type StatusTone } from './statustone'

export interface Headline {
  tone: StatusTone
  /** What follows the code: the status in words, or why a good status still failed. */
  words: string
}

/** A good status whose checks failed is red and says so: the number alone read as success. */
export function headlineOf(code: string, passed: boolean, reason: string): Headline {
  const tone = statusTone(code, passed)
  if (!passed && tone !== 'bad') return { tone: 'bad', words: 'check failed' }
  return { tone, words: reason }
}

/** "1/2" as the results chip writes it → "1 of 2"; "None" for a request with no checks. Checks that wait for a send are said so. */
export function checksFigure(chip: { mark: string; unrun: number; tone: string }): string {
  if (chip.unrun && chip.tone !== 'bad') return `${chip.unrun} not run`
  return chip.mark ? chip.mark.replace('/', ' of ') : 'None'
}

export interface ExtractedFigure {
  text: string
  /** Every name, with those the response did not have. */
  title: string
  lost: boolean
}

/** What the send took out of the response into variables; null when it tried nothing. Names only, never values. */
export function extractedFigure(extracted: { name: string; found: boolean }[]): ExtractedFigure | null {
  const found = extracted.filter((e) => e.found).map((e) => e.name)
  const lost = extracted.filter((e) => !e.found).map((e) => e.name)
  const first = lost.length ? lost : found
  if (!first.length) return null
  const more = first.length > 1 ? ` +${first.length - 1}` : ''
  const title = [found.length ? `Extracted: ${found.join(', ')}` : '', lost.length ? `Not found: ${lost.join(', ')}` : ''].filter(Boolean).join('. ')
  return { text: lost.length ? `${first[0]}${more} not found` : `${first[0]}${more}`, title, lost: lost.length > 0 }
}

/**
 * What the facts line ("HTTP/2 · br 3.0 KB → 40.3 KB") says, for its hover text: the codes are the server's own words, and
 * the line has no room to explain them.
 */
export const FACTS_HELP = [
  'How the response came:',
  'HTTP/2 · the protocol version (HTTP/1.1 is not shown)',
  'br · the compression the server used: br is Brotli, and gzip, deflate and zstd are the others',
  '3.0 KB → 40.3 KB · the size on the wire, then once unpacked',
  '2 redirects · the hops it passed through',
].join('\n')
