// The import wizard's kinds in groups, and the one default for files that already exist.
// Before: 14 kinds in one flat list, and the wizard stopped at an existing file while the paste offer kept the old one.

export interface KindLike {
  id: string
  label: string
  /** The menu section, from the Go table of import kinds. */
  group?: string
}

/** The kinds in sections, in the order the sections first appear; a kind with no group goes in "More". */
export function groupKinds<T extends KindLike>(kinds: T[]): { title: string; kinds: T[] }[] {
  const out: { title: string; kinds: T[] }[] = []
  const more: T[] = []
  for (const k of kinds) {
    if (!k.group) {
      more.push(k)
      continue
    }
    const g = out.find((x) => x.title === k.group)
    if (g) g.kinds.push(k)
    else out.push({ title: k.group, kinds: [k] })
  }
  return more.length ? [...out, { title: 'More', kinds: more }] : out
}

/** What to do with a file the import would write when it already exists: keep mine, add only the new ones. */
export const DEFAULT_EXISTING = 'skip'

export const EXISTING_CHOICES: { id: string; label: string }[] = [
  { id: 'skip', label: 'Keep mine, add only new files' },
  { id: 'overwrite', label: 'Overwrite them' },
  { id: 'refuse', label: 'Stop if any exist' },
]
