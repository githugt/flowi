// What the import screen lists in its preview: the requests, flows and the rest an import would make, each with
// where it lands and what happens to it if it exists. Go decides the kind, name and status of every file; this only
// groups and words them, so the screen and the tests agree.

export interface PreviewFile {
  rel: string
  exists: boolean
  remove: boolean
  /** request, flow, environment, auth, example, schema, document, proto or other. */
  kind: string
  /** The title of a request or flow, "" for a file that has none. */
  name: string
  /** new, same, differs or remove. */
  status: string
  /** The title of the different request or flow already at this path; absent or "" when none. */
  existingName?: string
  /** What a request shows where an HTTP request shows its method (GET, MQTT, SQS …); absent or "" when none. */
  verb?: string
  /** The person leaves it out of the import. */
  left?: boolean
}

/** What to do with files that already exist: the ids of EXISTING_CHOICES. */
export type ExistingMode = 'skip' | 'overwrite' | 'refuse'

export interface PreviewEntry {
  /** The planned file, which is what a duplicate's choice is kept by. */
  rel: string
  name: string
  /** The verb pill of a request (GET, MQTT, SQS …), "" for the rest. */
  verb: string
  /** Where it lands in the collection, without the folder of its kind and the extension: "demo/websocket/echo". */
  path: string
  status: string
  left: boolean
  /** What the status means with the chosen way to treat existing files. */
  note: string
  /** warn when the entry exists and the way chosen would replace it or stop; ok for a new one; muted for the rest. */
  tone: 'ok' | 'warn' | 'muted'
}

export interface PreviewGroup {
  kind: string
  title: string
  entries: PreviewEntry[]
}

// What a person thinks of as what they import, in the order they are listed; the other kinds are supporting files.
const GROUPS: { kind: string; title: string; folder: string; suffix: string }[] = [
  { kind: 'request', title: 'Requests', folder: 'requests/', suffix: '.req.yaml' },
  { kind: 'flow', title: 'Flows', folder: 'flows/', suffix: '.arazzo.yaml' },
  { kind: 'environment', title: 'Environments', folder: 'environments/', suffix: '.yaml' },
  { kind: 'auth', title: 'Authentications', folder: 'auths/', suffix: '.auth.yaml' },
  { kind: 'example', title: 'Examples', folder: 'requests/', suffix: '.json' },
  { kind: 'proto', title: '.proto files', folder: 'protos/', suffix: '' },
]

/** Where a file lands, as the person names things: its path below the folder of its kind, no extension. */
export function shownPath(f: Pick<PreviewFile, 'rel' | 'kind'>): string {
  const g = GROUPS.find((x) => x.kind === f.kind)
  if (!g) return f.rel
  const below = f.rel.startsWith(g.folder) ? f.rel.slice(g.folder.length) : f.rel
  return g.suffix && below.endsWith(g.suffix) ? below.slice(0, -g.suffix.length) : below
}

/** What happens to a file with this status when files that exist are treated as mode says. */
export function statusNote(status: string, mode: ExistingMode, existingName = ''): { note: string; tone: PreviewEntry['tone'] } {
  // Two operations can share a file name and still be different requests, so say which one is in the way.
  const inWay = existingName ? ` (${'“'}${existingName}${'”'})` : ''
  switch (status) {
    case 'new':
      return { note: 'new', tone: 'ok' }
    case 'same':
      return { note: 'already the same', tone: 'muted' }
    case 'remove':
      return { note: 'stale: removed', tone: 'warn' }
  }
  if (mode === 'overwrite') return { note: `exists${inWay}: will be replaced`, tone: 'warn' }
  if (mode === 'refuse') return { note: `exists${inWay}: stops the import`, tone: 'warn' }
  return { note: `exists${inWay}: yours is kept`, tone: 'warn' }
}

/** The files as lists of requests, flows and so on, each entry worded for the chosen way to treat existing ones. */
export function groupFiles(files: PreviewFile[], mode: ExistingMode): PreviewGroup[] {
  return GROUPS.map((g) => ({
    kind: g.kind,
    title: g.title,
    entries: files
      .filter((f) => f.kind === g.kind)
      .map((f) => ({ rel: f.rel, name: f.name || shownPath(f), verb: f.verb ?? '', path: shownPath(f), status: f.status, left: !!f.left, ...statusNote(f.status, mode, f.existingName) })),
  })).filter((g) => g.entries.length > 0)
}

/** The files that are not what the person imports: the kept document, response schemas and the like. */
export function supportingFiles(files: PreviewFile[]): PreviewFile[] {
  return files.filter((f) => !GROUPS.some((g) => g.kind === f.kind))
}

/** A request of the preview that the collection already has, and what is to be done with it. */
export interface PreviewDuplicate {
  rel: string
  name: string
  baseName: string
  /** The collection's request is the file the import writes: a re-import. */
  samePath: boolean
  /** leave, separate, version, scenario or overwrite; "" for a re-import follows the choice for files that exist. */
  action: string
  proposed: string
  why: string
}

/** What can be done with a duplicate, in the order the select offers them. A re-import cannot be kept beside itself;
 *  it follows the choice for files that exist unless one is made. */
export function duplicateOptions(d: Pick<PreviewDuplicate, 'samePath'>): { value: string; label: string }[] {
  const rest = [
    { value: 'version', label: 'Add as a version' },
    { value: 'scenario', label: 'Add as a scenario' },
    { value: 'overwrite', label: 'Replace what it sends' },
  ]
  return d.samePath
    ? [{ value: '', label: 'As chosen below' }, { value: 'leave', label: 'Keep mine' }, ...rest]
    : [{ value: 'leave', label: 'Leave out' }, { value: 'separate', label: 'Save as a request of its own' }, ...rest]
}

/** The options of the select that sets every duplicate at once: what fits all of them. */
export const allDuplicateOptions = [
  { value: 'leave', label: 'Leave them out' },
  { value: 'version', label: 'Add them as versions' },
  { value: 'scenario', label: 'Add them as scenarios' },
  { value: 'overwrite', label: 'Replace what they send' },
]

/** What a duplicate is, in words: what it duplicates, and what differs. */
export function duplicateNote(d: Pick<PreviewDuplicate, 'samePath' | 'baseName' | 'why'>): string {
  const what = d.samePath ? `Already in the collection as “${d.baseName}”.` : `Does what “${d.baseName}” does.`
  return d.why ? `${what} ${d.why[0].toUpperCase()}${d.why.slice(1)}.` : what
}

/** The duplicates by the file they are planned at. */
export function duplicatesByRel(list: PreviewDuplicate[]): Map<string, PreviewDuplicate> {
  return new Map(list.map((d) => [d.rel, d]))
}

/** Whether an action chosen changes a request the collection has (so the person is told what, first). */
export function changesExisting(list: PreviewDuplicate[]): boolean {
  return list.some((d) => d.action === 'overwrite' || d.action === 'version' || d.action === 'scenario')
}

/** The requests and flows that would be written (new, or existing and replaced) with this way to treat existing ones.
 *  A duplicate with an action of its own is not written as a file: it is left out or changes a request the collection has. */
function written(files: PreviewFile[], mode: ExistingMode, duplicates: PreviewDuplicate[]): PreviewFile[] {
  const acted = new Set(duplicates.filter((d) => d.action && d.action !== 'separate').map((d) => d.rel))
  return files.filter((f) => !f.left && !acted.has(f.rel) && (f.kind === 'request' || f.kind === 'flow') && (f.status === 'new' || (f.status === 'differs' && mode === 'overwrite')))
}

export function writtenCount(files: PreviewFile[], mode: ExistingMode, duplicates: PreviewDuplicate[] = []): number {
  return written(files, mode, duplicates).length
}

/** How the requests and flows of a preview compare with what is there, for the three numbers over the list. */
export function changeCounts(files: PreviewFile[]): { fresh: number; changed: number; same: number } {
  const of = (status: string) => files.filter((f) => (f.kind === 'request' || f.kind === 'flow') && f.status === status).length
  return { fresh: of('new'), changed: of('differs'), same: of('same') }
}

/** The text of the Import button: what it will do, in numbers. */
export function importLabel(files: PreviewFile[], mode: ExistingMode, skipped: number, duplicates: PreviewDuplicate[] = []): string {
  const list = written(files, mode, duplicates)
  const n = list.length
  const word = list.every((f) => f.kind === 'request') ? 'request' : list.every((f) => f.kind === 'flow') ? 'flow' : 'item'
  const what = n === 0 ? 'Import' : `Import ${n} ${word}${n === 1 ? '' : 's'}`
  return skipped > 0 ? `${what} (the rest)` : what
}

export interface PreviewStateInput {
  done?: string
  error?: string
  previewed: boolean
  previewing: boolean
  waiting: string
}

/** What the preview area shows: the result of an import, why there is no preview, a preview being read, or the preview. */
export type PreviewState = 'done' | 'failed' | 'ready' | 'reading' | 'waiting'

export function previewState(v: PreviewStateInput): PreviewState {
  if (v.done) return 'done'
  if (v.error) return 'failed'
  if (v.previewed) return 'ready'
  if (v.previewing) return 'reading'
  return 'waiting'
}
