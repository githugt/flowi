// Colours for a line of a request or a response as the run inspector prints it: the keys, strings, numbers and atoms of
// JSON in the syntax tokens (--syn-*), and the first line of a message ("POST https://…", "HTTP 422 …") in bold. The pieces
// joined are always the line itself, so a copy or a test that reads the text is not changed by the colours.
// Before: the lines of the inspector's diff were one colour, so a key, a value and a number were told apart by shape alone.

export type Piece = { t: string; c?: 'k' | 's' | 'n' | 'a' | 'b' }

const FIRST_LINE = /^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|QUERY|HTTP)\s/
// A key (a string a colon follows, the colon left alone), another string, a number after ": ", "[" or ", ", or true, false and null.
const TOKENS = /("(?:[^"\\]|\\.)*")(?=\s*:)|("(?:[^"\\]|\\.)*")|(:\s|\[|,\s)(-?\d[\d.eE+-]*)(?![\w"])|\b(true|false|null)\b/g

/** The line cut into coloured pieces; the plain text between them has no `c`. */
export function highlightLine(line: string): Piece[] {
  if (FIRST_LINE.test(line)) return [{ t: line, c: 'b' }]
  const out: Piece[] = []
  let at = 0
  const plain = (to: number) => {
    if (to > at) out.push({ t: line.slice(at, to) })
  }
  for (const m of line.matchAll(TOKENS)) {
    const start = m.index ?? 0
    plain(start)
    if (m[1] !== undefined) out.push({ t: m[1], c: 'k' })
    else if (m[2] !== undefined) out.push({ t: m[2], c: 's' })
    else if (m[4] !== undefined) {
      out.push({ t: m[3] })
      out.push({ t: m[4], c: 'n' })
    } else if (m[5] !== undefined) out.push({ t: m[5], c: 'a' })
    at = start + m[0].length
  }
  plain(line.length)
  return out
}
