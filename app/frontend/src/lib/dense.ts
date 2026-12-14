// The generated bindings type a Go map as `{ [key: string]?: V }`, whose values read as `V | undefined`. Go never sends a
// key with no value, so a screen that wants a plain `Record<string, V>` takes it through here instead of a cast.
// Before: each such prop was passed with `as unknown as Record<string, V>`.

/** The map without any key whose value is missing; the values are the ones it had. */
export function dense<V>(map: Readonly<Record<string, V | undefined>>): Record<string, V> {
  const out: Record<string, V> = {}
  for (const key of Object.keys(map)) {
    const value = map[key]
    if (value !== undefined) out[key] = value
  }
  return out
}
