// Each workspace gets a little character of its own, so the sidebar button and the lists of workspaces tell them apart at a glance instead of by a
// first letter. Left alone, the character comes from the workspace's folder name (which never changes, unlike its display name), through a hash, so it is
// the same every time and in every place and nothing has to be stored. The person can also choose one (workspace.yaml's avatar, picked in
// PersonaPicker.svelte); a choice this window does not know, from a newer version say, falls back to the automatic one. The tile is one of the icon colours
// of app.css (--ic-*, the loader's spectrum); the character's own colours are fixed in WorkspaceAvatar.svelte, and each is drawn to read on the tile it
// sits on.
// Before: a first letter on an accent gradient, the same colour for every workspace, and no way to choose.

export interface Persona {
  id: string
  /** What the picker calls it. */
  name: string
  /** The icon colour of its tile (--ic-<hue>). */
  hue: 'blue' | 'sky' | 'teal' | 'green' | 'amber' | 'pink' | 'purple'
}

/** The characters, in a fixed order: new ones go at the end, so the ids and the picker's order of the old ones stay. */
export const PERSONAS: readonly Persona[] = [
  { id: 'robot', name: 'Robot', hue: 'green' },
  { id: 'cat', name: 'Cat', hue: 'amber' },
  { id: 'fox', name: 'Fox', hue: 'purple' },
  { id: 'owl', name: 'Owl', hue: 'teal' },
  { id: 'astronaut', name: 'Astronaut', hue: 'blue' },
  { id: 'ghost', name: 'Ghost', hue: 'sky' },
  { id: 'penguin', name: 'Penguin', hue: 'pink' },
  { id: 'alien', name: 'Alien', hue: 'amber' },
  { id: 'bear', name: 'Bear', hue: 'sky' },
  { id: 'frog', name: 'Frog', hue: 'pink' },
  { id: 'wizard', name: 'Wizard', hue: 'teal' },
  { id: 'ninja', name: 'Ninja', hue: 'green' },
  { id: 'panda', name: 'Panda', hue: 'pink' },
  { id: 'bunny', name: 'Bunny', hue: 'sky' },
  { id: 'pig', name: 'Pig', hue: 'amber' },
  { id: 'unicorn', name: 'Unicorn', hue: 'teal' },
  { id: 'dragon', name: 'Dragon', hue: 'purple' },
  { id: 'pirate', name: 'Pirate', hue: 'green' },
  { id: 'viking', name: 'Viking', hue: 'blue' },
  { id: 'knight', name: 'Knight', hue: 'amber' },
  { id: 'chef', name: 'Chef', hue: 'sky' },
  { id: 'octopus', name: 'Octopus', hue: 'pink' },
  { id: 'bee', name: 'Bee', hue: 'blue' },
  { id: 'dog', name: 'Dog', hue: 'green' },
]

/**
 * How many of the characters, from the start of the list, the automatic choice draws from. It is fixed at the twelve there were first: the characters
 * added since are there to choose, and do not change the automatic character of any workspace (a longer list under the hash would).
 */
export const AUTOMATIC = 12

/** FNV-1a over the characters: small, and the same everywhere. */
function hashOf(text: string): number {
  let h = 0x811c9dc5
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i)
    h = Math.imul(h, 0x01000193) >>> 0
  }
  return h
}

/** The character with this id, or nothing for an id this window does not know. */
export function personaById(id: string | undefined): Persona | undefined {
  return id ? PERSONAS.find((p) => p.id === id) : undefined
}

/** The character of the workspace with this seed: the one chosen for it when that is known, else the one its folder name hashes to. */
export function personaFor(seed: string, chosen?: string): Persona {
  return personaById(chosen) ?? PERSONAS[hashOf(seed) % AUTOMATIC]
}

/** What a workspace's character is taken from: the last part of its folder's path, else the name it is shown by. */
export function workspaceSeed(path: string | undefined, fallback = ''): string {
  const last = (path ?? '').split(/[\\/]/).filter(Boolean).pop()
  return last || fallback
}
