// A message from Go that carries diagnostic codes ("FLW-WRITE-002: cannot create…") is shown as the sentence, with the
// code on a small line of its own below. The code is for a bug report or a search of the docs, not for reading first.
// Before: every toast began with the code, so the sentence started with a string nobody reads.

// Go now writes the code last ("cannot create… [FLW-WRITE-002]"); the old leading form is still read.
const LEADING = /^(FLW-[A-Z]+(?:-[A-Z]+)*-?\d*): /
const TRAILING = / \[(FLW-[A-Z]+(?:-[A-Z]+)*-?\d*)\]$/

/** The text without its codes (one per line of the message, leading or trailing) and the codes found, in order, once each. */
export function splitCodes(text: string): { body: string; codes: string[] } {
  const codes: string[] = []
  const lines = text.split('\n').map((line) => {
    const m = LEADING.exec(line) ?? TRAILING.exec(line)
    if (!m) return line
    if (!codes.includes(m[1])) codes.push(m[1])
    return line.replace(m[0], '')
  })
  return { body: lines.join('\n'), codes }
}
