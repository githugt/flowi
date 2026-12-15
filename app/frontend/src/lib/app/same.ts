// Whether an event carries what the app already holds. Go sends a whole view on every change, and often the same one
// again (a save that changed nothing, a refresh): replacing a deep $state object with an equal copy still wakes every
// derived value and effect that reads it.
//
// Compared as JSON: the views are plain data from Go, whose struct fields keep one order. A value JSON cannot hold
// (a function, a cycle) counts as changed, so the worst case is the old behaviour.
export function sameData(held: unknown, incoming: unknown): boolean {
  if (held === incoming) return true
  if (held === undefined || held === null || incoming === undefined || incoming === null) return false
  try {
    return JSON.stringify(held) === JSON.stringify(incoming)
  } catch {
    return false
  }
}

// The JSON of a value that is never changed after it arrives ($state.raw views are replaced, not mutated), kept so
// that holding it and comparing it again costs one stringify in total, not one per event.
const jsonOf = new WeakMap<object, string>()

function frozenJSON(v: object): string {
  let s = jsonOf.get(v)
  if (s === undefined) {
    s = JSON.stringify(v)
    jsonOf.set(v, s)
  }
  return s
}

// sameData for a held value that is $state.raw and never mutated in place: its JSON is remembered, so only the
// incoming value is stringified, and once. Do not use it on a deep $state proxy: edits would leave a stale JSON.
export function sameRaw(held: unknown, incoming: unknown): boolean {
  if (held === incoming) return true
  if (typeof held !== 'object' || typeof incoming !== 'object' || !held || !incoming) return false
  try {
    return frozenJSON(held) === frozenJSON(incoming)
  } catch {
    return false
  }
}
