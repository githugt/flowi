// What the Request sent tab shows, worked out from the parts Go lays out for the request as it went (the request line, a
// Headers table and one or more bodies). Pure functions, so the tab's words and its search can be tried without a window.
// Before: the tab drew the parts as they came, one under the other, with none of the Response tab's rows, search or views.
import type { PartView } from '$lib/app/types'
import type { Segment } from '$lib/code/highlight'

/** The kinds of request a send can be (RequestView.kind). */
export type SentKind = 'http' | 'async' | 'grpc' | 'dataset' | string

export interface SentSections {
  /** The request line: the verb (GET, GRPC, MQTT, SQL …) and where it went. */
  line: { method: string; url: string } | null
  /** The headers (a gRPC call's metadata); absent when the request sent none. */
  headers: PartView | null
  /** The bodies: one for a request, one per message for a message request. */
  bodies: PartView[]
  /** Anything else Go laid out (what a flow step passes in). */
  rest: PartView[]
}

/** "POST https://example.test/orders" as the verb and the address. A line with no space is all address. */
export function splitRequestLine(line: string): { method: string; url: string } {
  const at = line.indexOf(' ')
  return at < 0 ? { method: '', url: line } : { method: line.slice(0, at), url: line.slice(at + 1) }
}

/** Sorts the parts of a sent request into the places the tab draws them. */
export function sentSections(parts: readonly PartView[]): SentSections {
  const out: SentSections = { line: null, headers: null, bodies: [], rest: [] }
  for (const p of parts) {
    if (p.kind === 'lines' && !p.heading && !out.line && p.lines?.length) out.line = splitRequestLine(p.lines[0])
    else if (p.kind === 'table' && p.heading === 'Headers' && !out.headers) out.headers = p
    else if (p.kind === 'code') out.bodies.push(p)
    else out.rest.push(p)
  }
  return out
}

/** What the tab calls the body of this kind of request. */
export function bodyLabel(kind: SentKind, count: number): string {
  if (kind === 'dataset') return 'Query'
  if (kind === 'grpc' || kind === 'async') return count > 1 ? 'Messages' : 'Message'
  return 'Body'
}

/** What the tab calls the headers: a gRPC call sends metadata. */
export const headersLabel = (kind: SentKind): string => (kind === 'grpc' ? 'Metadata' : 'Headers')

/** The text as one line of JSON, or null when it is not JSON. */
export function compactJson(text: string): string | null {
  try {
    return JSON.stringify(JSON.parse(text))
  } catch {
    return null
  }
}

/** The parsed JSON of a text, for the tree; undefined when it is not JSON (a number or a string alone is not a tree). */
export function jsonTree(text: string): object | undefined {
  try {
    const v: unknown = JSON.parse(text)
    return v !== null && typeof v === 'object' ? v : undefined
  } catch {
    return undefined
  }
}

/** The views a body can be read in: a JSON body three ways, any other as it is. */
export function bodyViews(text: string): { id: 'pretty' | 'tree' | 'compact'; label: string }[] {
  if (jsonTree(text) === undefined) return []
  return [
    { id: 'pretty', label: 'Pretty' },
    { id: 'tree', label: 'Tree' },
    { id: 'compact', label: 'Compact' },
  ]
}

export interface MarkedSegment extends Segment {
  hit?: boolean
}

/** The coloured segments of a text with each match of `query` cut out as a hit, so a search keeps the colours. */
export function markSegments(segments: readonly Segment[], query: string): { segments: MarkedSegment[]; hits: number } {
  const q = query.trim().toLowerCase()
  if (!q) return { segments: [...segments], hits: 0 }
  const out: MarkedSegment[] = []
  let hits = 0
  for (const s of segments) {
    const lower = s.text.toLowerCase()
    let from = 0
    for (let at = lower.indexOf(q); at >= 0; at = lower.indexOf(q, from)) {
      if (at > from) out.push({ ...s, text: s.text.slice(from, at) })
      out.push({ ...s, text: s.text.slice(at, at + q.length), hit: true })
      hits++
      from = at + q.length
    }
    if (from < s.text.length) out.push({ ...s, text: s.text.slice(from) })
  }
  return { segments: out, hits }
}

/** How big a body text is in bytes, as a person reads it. */
export function sizeOfText(text: string): string {
  const n = new TextEncoder().encode(text).length
  return n < 1000 ? `${n} B` : `${(n / 1000).toFixed(1)} KB`
}
