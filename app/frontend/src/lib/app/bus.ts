// A tiny typed command bus: the palette, menu and keys say "do this"; the screen that owns it answers.
// A listener hears only what is emitted while it is subscribed, so a screen that mounts later does not replay old asks.

/** Every command, and what it carries (void: nothing). */
export interface Commands {
  /** Focus the sidebar's Jump to field (the "Filter the sidebar" command). */
  'jump': void
  /** Send the open request. */
  'send': void
  /** Ask where to keep the try-out request in front: its editor shows its Save dialog. */
  'keep': void
  /** Run the flow in front. */
  'run': void
  /** Open the flow in front's matrix, to run it once for each row of data. */
  'run-over-data': void
  /** Show a section of the open request ("Show the code"); the payload is the section's name. */
  'panel': string
  /** Open the Activity panel over the footer chip. */
  'activity': void
  /** Fold or unfold the sidebar (Ctrl+B). */
  'toggle-sidebar': void
}

type Listener<K extends keyof Commands> = (payload: Commands[K]) => void

const listeners: Partial<Record<keyof Commands, Set<(payload: never) => void>>> = {}

/** Listens for a command; returns the function that stops listening (return it from onMount). */
export function on<K extends keyof Commands>(name: K, fn: Listener<K>): () => void {
  const set = (listeners[name] ??= new Set()) as Set<Listener<K>>
  set.add(fn)
  return () => void set.delete(fn)
}

/** Tells every listener of a command. */
export function emit<K extends keyof Commands>(name: K, ...payload: Commands[K] extends void ? [] : [Commands[K]]): void {
  const set = listeners[name] as Set<Listener<K>> | undefined
  for (const fn of [...(set ?? [])]) fn(payload[0] as Commands[K])
}
