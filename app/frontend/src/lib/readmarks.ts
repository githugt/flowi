// The values of a response that something reads: an extraction takes them, a check looks at them, an outcome's rule
// decides by them. Go works out which (TryResult.reads, with normalized JSON paths); this turns that into what a row of
// the response tree looks up by its own path, and the words of its tooltip.
// Before: the tree showed every value alike, so a person could not see which ones the request depended on, and changed
// a field a check relied on without knowing.
import { fromSteps, parseSteps } from './ignorepaths'

/** The shape of the Go BodyReadView. */
export interface BodyRead {
  /** The value's place as a normalized JSON path ($['items'][0]['sku']). */
  path: string
  kind: string
  by: string
}

/** The readers of each value, by the path the tree gives its row ($.items[0].sku). */
export function readsByPath(reads: readonly BodyRead[]): Map<string, BodyRead[]> {
  const out = new Map<string, BodyRead[]>()
  for (const r of reads) {
    const steps = parseSteps(r.path)
    if (!steps) continue
    const path = fromSteps(steps as (string | number)[])
    out.set(path, [...(out.get(path) ?? []), r])
  }
  return out
}

/** How many rows of the tree hold a value that is read, for a branch to say it holds some. */
export function readsBelow(reads: Map<string, BodyRead[]>): Map<string, number> {
  const out = new Map<string, number>()
  for (const path of reads.keys()) {
    const steps = parseSteps(path) as (string | number)[] | null
    if (!steps) continue
    for (let n = 0; n < steps.length; n++) {
      const up = fromSteps(steps.slice(0, n))
      out.set(up, (out.get(up) ?? 0) + 1)
    }
  }
  return out
}

const WORDS: Record<string, string> = { extract: 'extracted into', check: 'checked by', outcome: 'decides the outcome' }

/** The tooltip and screen-reader text of a read value: "extracted into token · checked by status == 200". */
export function readTitle(list: readonly BodyRead[]): string {
  const parts = list.map((r) => {
    if (r.kind === 'extract') return `${WORDS.extract} ${r.by || '(unnamed)'}`
    if (r.kind === 'check') return `${WORDS.check} ${r.by}`
    return `${WORDS.outcome} ${r.by}`
  })
  return [...new Set(parts)].join(' · ')
}
