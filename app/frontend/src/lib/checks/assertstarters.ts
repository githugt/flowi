// Checks offered from the response on screen, so writing one starts from a click instead of an empty box.
// Before: the Checks tab was a blank text row with a help popover; nothing suggested a rule from the response.
import type { ResponseView } from '$lib/app/types'

export interface Starter {
  label: string
  /** The check, as written in the request's assert list. */
  line: string
}

/** How many of each kind of starter are offered. */
export interface StarterOptions {
  /** The top-level fields of the response that get a check. */
  maxFields: number
  /** The fields of the request that the response gives back. */
  maxEchoes: number
}

/** What the Assert tab offers. Shared and frozen: one object for every render. */
export const DEFAULT_STARTERS: Readonly<StarterOptions> = Object.freeze({ maxFields: 6, maxEchoes: 3 })

/** Every starter, for a test of what is offered. */
export const ALL_STARTERS: Readonly<StarterOptions> = Object.freeze({ maxFields: Infinity, maxEchoes: Infinity })

const SIMPLE_KEY = /^[A-Za-z_][A-Za-z0-9_]*$/

const literal = (v: unknown): string | null => {
  if (typeof v === 'string') return v.length <= 40 ? JSON.stringify(v) : null // a long text is not a good thing to pin
  if (typeof v === 'number' || typeof v === 'boolean') return String(v)
  return null
}

/** A check that the value at a path is what it is now: `body.items[0].status == "active"`. */
export function valueCheck(path: string, value: unknown): string | null {
  const lit = literal(value)
  if (lit !== null) return `${path} == ${lit}`
  if (Array.isArray(value)) return `len(${path}) == ${value.length}`
  return value === null ? `${path} == empty` : `${path} != empty`
}

/**
 * Checks that the response gives back what the request sent: a field of the JSON body written in the editor that the
 * response holds with the same value (body.content == request.json.content). A value that is a placeholder is left
 * out, since what was sent is not known from the editor.
 */
export function echoChecks(sent: unknown, received: unknown, max = DEFAULT_STARTERS.maxEchoes): Starter[] {
  const isObject = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
  if (!isObject(sent) || !isObject(received)) return []
  const out: Starter[] = []
  for (const [key, value] of Object.entries(sent)) {
    if (out.length >= max) break
    if (!SIMPLE_KEY.test(key) || literal(value) === null || !(key in received) || received[key] !== value) continue
    const line = `body.${key} == request.json.${key}`
    out.push({ label: `${key} is what was sent`, line })
  }
  return out
}

/** The checks a response suggests: its status, its time bound, its top-level JSON fields, what it gives back of the request. Empty with no response. */
export function startersFor(
  r: (Pick<ResponseView, 'code' | 'bodyJson'> & Partial<Pick<ResponseView, 'contentType'>>) | null | undefined,
  sentJson?: unknown,
  options: Readonly<StarterOptions> = DEFAULT_STARTERS,
): Starter[] {
  if (!r) return []
  const out: Starter[] = []
  const code = Number(r.code)
  if (Number.isInteger(code) && code > 0) {
    out.push({ label: `Status is ${code}`, line: `status == ${code}` })
    const family = Math.floor(code / 100)
    if (family === 2) out.push({ label: 'Status is 2xx', line: 'status >= 200 and status < 300' })
  }
  out.push({ label: 'Responds within 1 s', line: 'response.time < 1s' })
  if (r.contentType?.toLowerCase().includes('json')) out.push({ label: 'Content type is JSON', line: 'headers["content-type"] contains "json"' })
  const json = r.bodyJson
  if (json && typeof json === 'object' && !Array.isArray(json)) {
    for (const [key, value] of Object.entries(json as Record<string, unknown>).slice(0, options.maxFields)) {
      if (!SIMPLE_KEY.test(key)) continue
      const line = valueCheck(`body.${key}`, value)
      if (line) out.push({ label: line, line })
    }
  } else if (Array.isArray(json)) {
    out.push({ label: 'The list is not empty', line: 'len(body) > 0' })
  }
  out.push(...echoChecks(sentJson, json, options.maxEchoes))
  return out
}
