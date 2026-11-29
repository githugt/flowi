// A message from Go that carries diagnostic codes ("FLW-WRITE-002: cannot create…") is shown as the sentence, with the
// code on a small line of its own below. The code is for a bug report or a search of the docs, not for reading first.
// Before: every toast began with the code, so the sentence started with a string nobody reads.

const CODE = /^(FLW-[A-Z]+-\d{3}): /

/** The text without its leading codes (one per line of the message) and the codes found, in order, once each. */
export function splitCodes(text: string): { body: string; codes: string[] } {
  const codes: string[] = []
  const lines = text.split('\n').map((line) => {
    const m = CODE.exec(line)
    if (!m) return line
    if (!codes.includes(m[1])) codes.push(m[1])
    return line.slice(m[0].length)
  })
  return { body: lines.join('\n'), codes }
}
