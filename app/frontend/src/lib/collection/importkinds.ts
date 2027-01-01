// The mark of each kind the import reads, and the one default for files that already exist.
// Before: 14 kinds in one flat list, and the wizard stopped at an existing file while the paste offer kept the old one.

export interface KindMark {
  id: string
  label: string
  icon: string
  tone: string
}

// The order they are shown in; a kind that is not here follows with a plain mark.
const MARKS: KindMark[] = [
  { id: 'openapi', label: 'OpenAPI', icon: 'code', tone: 'var(--c-green)' },
  { id: 'asyncapi', label: 'AsyncAPI', icon: 'bolt', tone: 'var(--c-purple)' },
  { id: 'postman', label: 'Postman', icon: 'send', tone: 'var(--warn)' },
  { id: 'bruno', label: 'Bruno', icon: 'folder', tone: 'var(--c-amber)' },
  { id: 'insomnia', label: 'Insomnia', icon: 'layers', tone: 'var(--c-purple)' },
  { id: 'har', label: 'HAR', icon: 'globe', tone: 'var(--c-teal)' },
  { id: 'curl', label: 'curl', icon: 'code', tone: 'var(--muted)' },
  { id: 'http', label: '.http', icon: 'file', tone: 'var(--c-blue)' },
  { id: 'proto', label: 'gRPC', icon: 'globe', tone: 'var(--c-sky)' },
  { id: 'arazzo', label: 'Arazzo', icon: 'layers', tone: 'var(--c-pink)' },
  { id: 'thunderclient', label: 'Thunder', icon: 'bolt', tone: 'var(--c-red)' },
  { id: 'hoppscotch', label: 'Hoppscotch', icon: 'globe', tone: 'var(--c-green)' },
  { id: 'openrpc', label: 'OpenRPC', icon: 'code', tone: 'var(--c-blue)' },
  { id: 'mermaid', label: 'Mermaid', icon: 'chart', tone: 'var(--c-green)' },
]

/** The kinds Go offers, each with its short name and mark. */
export function kindMarks(kinds: { id: string; label: string }[]): KindMark[] {
  const known = MARKS.filter((m) => kinds.some((k) => k.id === m.id))
  const rest = kinds.filter((k) => !MARKS.some((m) => m.id === k.id)).map((k) => ({ id: k.id, label: k.label, icon: 'file', tone: 'var(--muted)' }))
  return [...known, ...rest]
}

/** What to do with a file the import would write when it already exists: keep mine, add only the new ones. */
export const DEFAULT_EXISTING = 'skip'

export const EXISTING_CHOICES: { id: string; label: string }[] = [
  { id: 'skip', label: 'Keep mine, add only new files' },
  { id: 'overwrite', label: 'Overwrite them' },
  { id: 'refuse', label: 'Stop if any exist' },
]
