// What the request toolbar says of a connection test, and what the response pane says of one that failed. The words in
// the toolbar stay short; the whole reason is for the pane (and for a screen reader, which hears it from the toolbar).
// Before: a failure was one clipped line in the toolbar, `Failed: connecting to kafka://localhost:9092:…`, with the rest
// only in a tooltip.
import type { ConnectionInfo } from './lib/types'

export type ConnectionKind = 'connect' | 'http' | 'grpc' | 'file'

export interface Verdict {
  /** The short words the toolbar shows; "" when there is nothing to say yet. */
  words: string
  /** All of it, for the tooltip and the screen reader. */
  full: string
  tone: 'ok' | 'bad' | ''
}

/** The pane's banner is for a test that ended in a failure; a test still running or not tried has none. */
export function failedTest(info: ConnectionInfo | undefined): ConnectionInfo | null {
  return info && !info.busy && info.status === 'failed' ? info : null
}

/** The toolbar's verdict: short for a pass and for a failure; the reason of a failure is in `full` and in the pane. */
export function connectionVerdict(info: ConnectionInfo, kind: ConnectionKind): Verdict {
  const detail = info.detail ?? ''
  const where = info.target ? `${info.target}\n` : ''
  if (info.busy) return { words: 'Testing…', full: 'Testing the connection', tone: '' }
  switch (info.status) {
    case 'ok': {
      const words = kind === 'connect' || kind === 'grpc' ? `Connected · ${info.tookMs} ms` : `${detail || 'OK'}${kind === 'http' ? ` · ${info.tookMs} ms` : ''}`
      return { words, full: `${where}${words}`, tone: 'ok' }
    }
    case 'failed':
      return { words: 'Test failed', full: `Test failed. ${where}${detail}`.trim(), tone: 'bad' }
    case 'unsupported':
      return { words: detail, full: `${where}${detail}`.trim(), tone: '' }
  }
  return { words: '', full: '', tone: '' }
}
