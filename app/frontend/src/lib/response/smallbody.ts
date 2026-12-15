// A JSON body small enough to read at a glance: its tree starts all open.

/** The most JSON text, written without spaces, that still counts as small. */
export const SMALL_BODY = 4096

export function isSmallBody(value: unknown): boolean {
  if (value === null || typeof value !== 'object') return false
  return JSON.stringify(value).length <= SMALL_BODY
}
