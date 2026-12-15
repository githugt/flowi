// The environment a collection is pinned to, and when the pin is used. A pin is a convenience of this machine (it is not
// written into the collection, so it does not reach the people who share it); it is kept in the window's storage like
// the tab that was in front.
//
// Using it: opening a collection (a tab of it comes to the front) switches to its pinned environment. A person who then
// chooses another one for it is not put back for every request: that choice is the one used for that collection until
// the window closes (`session`), and the pin is the one used from the next start.
// Before: the environment was one choice for the whole window, set again by hand on every switch between collections.

const KEY = 'flowi.env.pins'

/** Collection id → environment name. */
export type Pins = Record<string, string>

interface Store {
  getItem(k: string): string | null
  setItem(k: string, v: string): void
}

export function loadPins(store: Store): Pins {
  try {
    const raw = JSON.parse(store.getItem(KEY) ?? '{}') as unknown
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {}
    return Object.fromEntries(Object.entries(raw).filter(([k, v]) => k && typeof v === 'string' && v))
  } catch {
    return {}
  }
}

export function savePins(store: Store, pins: Pins) {
  try {
    store.setItem(KEY, JSON.stringify(pins))
  } catch {
    // storage may be blocked: the pin then lasts until the window closes
  }
}

/** The pin of a collection with `name` set, or without it when `name` is ''. A new object: the state is replaced whole. */
export function withPin(pins: Pins, collection: string, name: string): Pins {
  const next = { ...pins }
  if (name) next[collection] = name
  else delete next[collection]
  return next
}

/**
 * The environment to switch to when `collection` comes to the front: the one chosen for it this session ("" is a choice:
 * no environment), else its pin. undefined when it has neither, or the pinned one is gone (the window then keeps what it
 * has), or it is already `selected` (left out, a run's start has none to compare with).
 */
export function envOnEntering(collection: string, pins: Pins, session: Pins, environments: string[], selected?: string): string | undefined {
  const want = collection in session ? session[collection] : pins[collection]
  if (want === undefined || want === selected || (want !== '' && !environments.includes(want))) return undefined
  return want
}

/** Why pinning `name` needs a second look, in words; '' when it does not. */
export function pinCaution(name: string, protectedEnvs: string[], collectionLabel: string): string {
  return protectedEnvs.includes(name) ? `${name} asks before a request that changes data is sent. Pinned, it is the environment every time ${collectionLabel} is opened.` : ''
}

/** The collection a tree row (a collection, a folder, a request or a flow) is in; '' for a row of another kind. */
export function collectionOfAnyRow(row: string): string {
  return /^[crf]:([^:/]+)/.exec(row)?.[1] ?? ''
}
