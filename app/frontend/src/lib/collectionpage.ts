// The page of one collection: which tab node it has, and the words it uses for what the library measured.

/** The node of a collection's page in the tab strip: screen:collection:<id>, one tab for each collection. */
export const PAGE_PREFIX = 'screen:collection:'

export const pageNode = (collection: string): string => PAGE_PREFIX + collection

/** The collection a page tab belongs to; '' for any other node. */
export const pageCollection = (node: string): string => (node.startsWith(PAGE_PREFIX) ? node.slice(PAGE_PREFIX.length) : '')

/** The collection id a sidebar row stands for ("c:<id>" for a collection row); '' for a row of another kind. */
export const collectionOfRow = (row: { id: string; kind: string } | undefined): string =>
  row?.kind === 'collection' ? row.id.replace(/^c:/, '') : ''

/** One line of the Health tab: a thing and why it is listed. */
export interface PageItem {
  /** file, flow, contract or drift for a problem; flow or request for what is not exercised. */
  kind: string
  subject: string
  /** The tree row that opens it; '' for a file. */
  node: string
  why: string
  notes: string[]
}

/** One API document of a collection: imported, a .proto file, or written by Flowi from the requests. */
export interface PageDocument {
  name: string
  kind: string
  origin: 'imported' | 'protobuf' | 'generated'
  file: string
  covers: string
  /** Requests an imported document makes; -1 when that is not known. */
  requests: number
  /** An imported document no request uses any more. */
  orphan: boolean
  /** What saves it as a file; '' when it cannot be saved from here. */
  export: string
  removable: boolean
}

/** The word a document row wears for where it came from. */
export function documentOrigin(origin: string): string {
  return origin === 'generated' ? 'generated' : origin === 'protobuf' ? 'kept as it is' : 'imported'
}

/** What that word means, for its tooltip. */
export function documentOriginHint(origin: string): string {
  if (origin === 'generated') return 'Written by Flowi from your requests and rewritten when a request changes'
  if (origin === 'protobuf') return 'A .proto file of the collection; saved as it is'
  return 'Kept at import, so an update can be compared with it'
}

export interface PageState {
  /** Requests no flow calls (0 when the collection has no flow at all) of all of them. */
  requestsUncalled: number
  requestsTotal: number
  /** What needs attention, worst first; and what nothing has put to the test, which is not a problem. */
  problems: PageItem[]
  notExercised: PageItem[]
  failing: number
  neverRan: number
  broken: string[]
  specTotal: number
  specErrors: number
  /** Suggestions (notes) of the rules: not problems, so they never make the page look bad. */
  specNotes?: number
  impactBroken: number
  driftMoved: number
}

export interface Headline {
  text: string
  /** ok: nothing to look at; bad: a flow fails or a file is unreadable; warn: a response moved or a document has a warning. */
  tone: 'ok' | 'warn' | 'bad'
}

const plural = (n: number, one: string, many = one + 's') => `${n} ${n === 1 ? one : many}`

/** "12 descriptions: 1 OpenAPI, 11 AsyncAPI": what a folded list of kept descriptions holds. */
export function kindSummary(specs: { kind: string }[]): string {
  const by = new Map<string, number>()
  for (const s of specs) by.set(s.kind || 'Other', (by.get(s.kind || 'Other') ?? 0) + 1)
  return `${plural(specs.length, 'description')}: ${[...by].map(([k, n]) => `${n} ${k}`).join(', ')}`
}

export interface HeadlinePart {
  text: string
  tone: 'bad' | 'warn'
}

/**
 * What needs a look, worst first, each with its own tone: a failing flow is bad and a warning on the description is a
 * warning. Before: the line was one chip painted by its worst part, so "1 flow failing · 2 warnings" was all red and
 * the warnings looked like errors. A flow that never ran and a request no flow calls are not here: see quietParts.
 */
export function headlineParts(s: PageState): HeadlinePart[] {
  const parts: HeadlinePart[] = []
  const add = (n: number, tone: HeadlinePart['tone'], text: string) => {
    if (n > 0) parts.push({ text, tone })
  }
  add(s.failing, 'bad', `${plural(s.failing, 'flow')} failing`)
  add(s.broken.length, 'bad', `${plural(s.broken.length, 'file')} that cannot be read`)
  add(s.specErrors, 'bad', `${plural(s.specErrors, 'rule error')} in the imported documents`)
  add(s.impactBroken, 'bad', `${plural(s.impactBroken, 'operation')} that something reads wrongly`)
  add(s.driftMoved, 'warn', `${plural(s.driftMoved, 'operation')} whose responses moved`)
  // Before: a warning was worded "note", and a real note was not counted: the line read "Nothing needs a look" over a
  // page that listed suggestions.
  const warned = s.specTotal - s.specErrors
  add(warned, 'warn', `${plural(warned, 'warning')} in the imported documents`)
  return parts
}

/**
 * What nothing has put to the test: counted, and said apart from the problems, because it is a fact about coverage and
 * not something wrong. Before: it stood among the warnings, so a collection with a flow that never ran looked unwell.
 */
export function quietParts(s: PageState): string[] {
  const parts: string[] = []
  if (s.neverRan > 0) parts.push(`${plural(s.neverRan, 'flow')} never ran`)
  if (s.requestsUncalled > 0) parts.push(`${plural(s.requestsUncalled, 'request')} no flow calls`)
  return parts
}

export interface HeadlineChip {
  text: string
  tone: 'ok' | 'info' | 'warn' | 'bad'
}

/**
 * The chips of the line at the top of the page: one for each thing that needs a look, then one for the suggestions on
 * the API description (they need nothing, so they are information), and "Nothing needs a look" when there is no
 * problem. Before: with no problem the line was one green chip that also carried the suggestions, while with problems
 * each was a chip of its own.
 */
export function headlineChips(s: PageState): HeadlineChip[] {
  const chips: HeadlineChip[] = headlineParts(s)
  if (chips.length === 0) chips.push({ text: 'Nothing needs a look', tone: 'ok' })
  for (const q of quietParts(s)) chips.push({ text: q, tone: 'info' })
  const notes = s.specNotes ?? 0
  if (notes > 0) chips.push({ text: `${plural(notes, 'suggestion')} in the imported documents`, tone: 'info' })
  return chips
}

/** One line on how the collection stands, worst first: what to look at before anything else. */
export function headline(s: PageState): Headline {
  const parts = headlineParts(s)
  const notes = s.specNotes ?? 0
  if (parts.length === 0) {
    const also = [...quietParts(s), ...(notes > 0 ? [`${plural(notes, 'suggestion')} in the imported documents`] : [])]
    return { text: also.length ? `Nothing needs a look. ${also.join(' · ')}.` : 'Nothing needs a look.', tone: 'ok' }
  }
  return { text: parts.map((p) => p.text).join(' · '), tone: parts.some((p) => p.tone === 'bad') ? 'bad' : 'warn' }
}

/** The pill a problem of the Health tab wears: what kind it is, and how bad. */
export function problemBadge(kind: string): { label: string; tone: 'bad' | 'warn' } {
  switch (kind) {
    case 'file':
      return { label: 'Unreadable', tone: 'bad' }
    case 'flow':
      return { label: 'Failing', tone: 'bad' }
    case 'contract':
      return { label: 'Read wrongly', tone: 'bad' }
    default:
      return { label: 'Moved', tone: 'warn' }
  }
}

/** The tone of a saved run's status in a Status pill. */
export function runTone(status: string): '' | 'ok' | 'bad' | 'warn' {
  if (status === 'passed') return 'ok'
  if (status === '') return ''
  if (status === 'skipped' || status === 'cancelled') return 'warn'
  return 'bad'
}

/** "3 of 5" for statuses a run got of the ones the description documents. */
export const ofTotal = (n: number, total: number): string => `${n} of ${total}`

export interface SpecRule {
  name: string
  about: string
  default: string
  level: string
  chosen: boolean
}

/** What a rule's select offers: its default first (so choosing it forgets the choice), then the four levels. A note is
 *  a suggestion listed on the collection's page; a warning or an error is a problem that also reaches the Problems panel. */
export function levelChoices(rule: SpecRule): { value: string; label: string }[] {
  return [
    { value: '', label: `Default (${rule.default})` },
    { value: 'off', label: 'Off' },
    { value: 'note', label: 'Note' },
    { value: 'warning', label: 'Warning' },
    { value: 'error', label: 'Error' },
  ]
}

export interface FindingPlace { what: string; file: string; line: number; path: string; node: string }
export interface FindingGroup { rule: string; about: string; hint: string; severity: string; count: number; places: FindingPlace[] }

/** The rules "Edit wording…" puts right: it changes the API's description and each operation's summary and description. */
const WORDING_RULES = ['info-description', 'operation-description']
export const fixableByWording = (rule: string): boolean => WORDING_RULES.includes(rule)

/** How to put a rule right, as a sentence: the hint is written as a clause after a dash. */
export const findingHint = (hint: string): string => (hint ? hint.charAt(0).toUpperCase() + hint.slice(1) + (/[.!?]$/.test(hint) ? '' : '.') : '')

/** Where in a file a finding is: "descriptions/pets.openapi.yaml:12". */
export const placeAt = (p: FindingPlace): string => (p.line ? `${p.file}:${p.line}` : p.file)

/** The tone of a finding's severity chip. */
export const findingTone = (severity: string): 'bad' | 'info' | 'warn' => (severity === 'error' ? 'bad' : severity === 'note' ? 'info' : 'warn')

/** The value a rule's select shows: '' when the collection chose nothing. */
export const levelShown = (rule: SpecRule): string => (rule.chosen ? rule.level : '')

/** Who reads an operation's responses and whether they still fit its contract (what the library's Impact says). */
export interface Impact {
  consumers: number
  broken: number
  unknown: number
  contract: string
  notes: string[]
}

/** What the last drift check on the page found for an operation. */
export interface Drift {
  checked: boolean
  at: string
  via: string[]
  new: number
  missing: number
  changed: number
  noSchema: boolean
  notes: string[]
}

export type Tone = '' | 'ok' | 'warn' | 'bad'

/** One line on who reads an operation, with the tone of its worst part. */
export function impactText(i: Impact): { text: string; tone: Tone } {
  if (i.consumers === 0) return { text: 'nothing reads its responses', tone: '' }
  const readers = plural(i.consumers, 'reader')
  if (i.broken > 0) return { text: `${readers}, ${i.broken} no longer fit${i.broken === 1 ? 's' : ''} its contract`, tone: 'bad' }
  if (i.unknown > 0) return { text: `${readers}, ${i.unknown} cannot be judged: no example or saved response`, tone: 'warn' }
  return { text: `${readers}, all fit its ${i.contract === 'example' ? 'pinned example' : 'last saved response'}`, tone: 'ok' }
}

/** The differences a drift check found, in all. */
export const driftMoved = (d: Drift): number => d.new + d.missing + d.changed

/** One line on what a drift check found; "not checked" until a flow that calls the operation was checked. */
export function driftText(d: Drift): { text: string; tone: Tone } {
  if (!d.checked) return { text: 'not checked', tone: '' }
  const moved = driftMoved(d)
  if (moved === 0) return d.noSchema ? { text: 'no stored schema to compare with', tone: 'warn' } : { text: 'no change', tone: 'ok' }
  const parts = [d.new && `${d.new} new`, d.missing && `${d.missing} missing`, d.changed && `${d.changed} changed`].filter(Boolean)
  return { text: `${moved} moved: ${parts.join(', ')}`, tone: d.missing + d.changed > 0 ? 'bad' : 'warn' }
}

export interface Endpoint {
  node: string
  path: string
  name: string
  summary: string
  verb: string
  where: string
  folder: string
  tags: string[]
  status?: { name: string; color: string; icon: string; from?: string; inherited?: boolean; unknown?: boolean }
  operation: string
  versions: string[]
  used: string[]
  statuses: { status: number; seen: boolean }[]
  unread: number
  impact: Impact
  drift: Drift
  /** How sending it changes data ("POST", "GraphQL mutation"); '' when it only reads. */
  writes: string
  /** A drift check can send it and compare the response. */
  checkable: boolean
}

export type GroupBy = 'path' | 'tags' | 'folder' | 'status'

export const GROUPINGS: { id: GroupBy; label: string }[] = [
  { id: 'path', label: 'Paths' },
  { id: 'tags', label: 'Tags' },
  { id: 'folder', label: 'Folders' },
  { id: 'status', label: 'Status' },
]

export interface EndpointGroup {
  key: string
  endpoints: Endpoint[]
}

/** What a group is called when the endpoint has no value to group by. */
const NONE: Record<Exclude<GroupBy, 'path'>, string> = { tags: 'No tag', folder: 'Top level', status: 'No status' }

const keysOf = (e: Endpoint, by: GroupBy): string[] => {
  if (by === 'path') return [e.where]
  if (by === 'tags') return e.tags.length ? e.tags : [NONE.tags]
  if (by === 'folder') return [e.folder || NONE.folder]
  return [e.status?.name || NONE.status]
}

/**
 * The endpoints in groups, in the order the list gives them within a group. An endpoint with several tags is in each of
 * them. Groups are sorted by name, with the group of endpoints that have no value last.
 */
export function groupEndpoints(list: Endpoint[], by: GroupBy): EndpointGroup[] {
  const groups = new Map<string, Endpoint[]>()
  for (const e of list) for (const k of keysOf(e, by)) groups.set(k, [...(groups.get(k) ?? []), e])
  const none = by === 'path' ? '' : NONE[by]
  return [...groups.entries()]
    .sort(([a], [b]) => (a === none ? 1 : b === none ? -1 : a.localeCompare(b)))
    .map(([key, endpoints]) => ({ key, endpoints }))
}

/** "3 methods" for a path, "3 endpoints" for the other groupings. */
export const groupCount = (n: number, by: GroupBy): string => `${n} ${by === 'path' ? (n === 1 ? 'method' : 'methods') : n === 1 ? 'endpoint' : 'endpoints'}`

/** Whether an endpoint matches words typed in the filter: any part of its verb, path, name, summary, tags or operation. */
export function endpointMatches(e: Endpoint, query: string): boolean {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  const hay = [e.verb, e.where, e.path, e.name, e.summary, e.operation, ...e.tags].join(' ').toLowerCase()
  return words.every((w) => hay.includes(w))
}

/** Who reads a name, short: "orders/list, nightly and 2 more". The whole list is the tooltip. */
export function usesText(uses: { name: string }[]): string {
  const names = [...new Set(uses.map((u) => u.name))]
  if (names.length === 0) return 'nothing'
  if (names.length <= 2) return names.join(', ')
  return `${names.slice(0, 2).join(', ')} and ${names.length - 2} more`
}

export interface PageAuth { name: string; kind: string; requests: string[]; defaultFor: string[]; inherits: number }
export interface PageBlueprint { name: string; params: number }
export interface PageOverlay { name: string; requests: number; shared: number; flows: string[] }
export interface PageDependency { name: string; repo: string; mounted: boolean; reaches: string[] }

/** "a, b and c" for a few names. */
const andList = (names: string[]): string => (names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`)

/**
 * Where an authentication is used: the requests that name it, the places it is the default, and the requests that
 * get it from such a default. A default set outside the collection (a setting of the person's) is not seen here,
 * so "nothing here uses it" says so.
 */
export function authUseText(a: PageAuth): string {
  const parts: string[] = []
  if (a.requests.length) parts.push(`named by ${plural(a.requests.length, 'request')}`)
  if (a.defaultFor.length) parts.push(`default for ${andList(a.defaultFor)}`)
  if (a.inherits) parts.push(`${plural(a.inherits, 'more request')} ${a.inherits === 1 ? 'gets' : 'get'} it from that default`)
  return parts.length ? parts.join(' · ') : 'nothing here uses it'
}

/** What an overlay changes and who applies it. It can also be picked when sending, so no flow applying it is not "unused". */
export function overlayUseText(o: PageOverlay): string {
  const parts: string[] = []
  if (o.requests) parts.push(`changes ${plural(o.requests, 'request')} by name`)
  if (o.shared) parts.push(`${plural(o.shared, 'change')} for every request it is used on`)
  parts.push(o.flows.length ? `applied by ${andList(o.flows)}` : 'no flow applies it (pick it when sending)')
  return parts.join(' · ')
}

export const blueprintText = (b: PageBlueprint): string => (b.params ? plural(b.params, 'parameter') : 'no parameters')

/** Whether a dependency is open, and which flows of this collection reach into it. */
export function dependencyText(d: PageDependency): string {
  return d.reaches.length ? `reached by ${andList(d.reaches)}` : 'no flow reaches into it'
}

export interface PageFile { path: string; kind: string; state: 'found' | 'missing' | 'outside'; requests: string[] }
export interface PageFiles { files: PageFile[]; unchecked: number }

const FILE_KINDS: Record<string, string> = { body: 'request body', upload: 'upload', proto: '.proto file', import: '.proto import folder', data: 'data file' }
export const fileKind = (kind: string): string => FILE_KINDS[kind] ?? kind

/** What a file's state means for the requests that read it. */
export function fileStateText(f: PageFile): string {
  if (f.state === 'missing') return 'not there'
  if (f.state === 'outside') return 'outside the collection, so Flowi will not read it'
  return 'there'
}

/** One line over the whole list: how many are not there, how many outside, and the paths no one can check yet. */
export function filesSummary(f: PageFiles): string {
  const missing = f.files.filter((x) => x.state === 'missing').length
  const outside = f.files.filter((x) => x.state === 'outside').length
  const parts = [
    missing ? `${missing} not there` : '',
    outside ? `${outside} outside the collection` : '',
    f.unchecked ? `${plural(f.unchecked, 'path')} built from a variable, not checked` : '',
  ].filter(Boolean)
  if (f.files.length === 0 && parts.length === 0) return 'No request reads a file.'
  return parts.length ? `${plural(f.files.length, 'file')}: ${parts.join(', ')}.` : `${plural(f.files.length, 'file')}, all there.`
}

export interface PageWhere { request: string; node: string; part: string; where: string }
export interface PageSchemas {
  total: number; inferred: number; document: number; edited: number
  requests: { request: string; node: string; parts: { label: string; source: string; fields: number }[] }[]
  without: { name: string; node: string }[]
  shapes: { name: string; fields: string[]; requests: number; where: PageWhere[] }[]
  conflicts: { field: string; variants: { type: string; where: PageWhere[] }[] }[]
  links: PageLinks
}

const SCHEMA_SOURCES: Record<string, string> = { inferred: 'learned from sends', openapi: 'from an API document', user: 'edited by hand' }
export const schemaSource = (source: string): string => SCHEMA_SOURCES[source] ?? source

/** One line over the stored schemas: how many, and where they came from. */
export function schemasSummary(s: PageSchemas): string {
  if (s.total === 0) return 'Nothing is stored yet. Flowi learns a schema from the JSON of a request and its responses when you send it.'
  const parts = [
    s.inferred ? `${s.inferred} ${SCHEMA_SOURCES.inferred}` : '',
    s.document ? `${s.document} ${SCHEMA_SOURCES.openapi}` : '',
    s.edited ? `${s.edited} ${SCHEMA_SOURCES.user}` : '',
  ].filter(Boolean)
  return `${plural(s.total, 'schema')}: ${parts.join(', ')}.`
}

/** Where in a request a field or shape sits, in words: "response 200, $.items[]". */
export const whereText = (w: PageWhere): string => `${w.part}, ${w.where}`

/** What a shape is made of, short: "id, name, email and 3 more". */
export function shapeFields(fields: string[]): string {
  if (fields.length <= 4) return fields.join(', ')
  return `${fields.slice(0, 4).join(', ')} and ${fields.length - 4} more`
}

/** What a field is, per type: "string in 3 places, number in 1". */
export function variantsText(variants: { type: string; where: unknown[] }[]): string {
  return variants.map((v) => `${v.type} in ${plural(v.where.length, 'place')}`).join(', ')
}

export interface LinkSource { from: string; node: string; field: string; type: string; status: 'wired' | 'confirmed' | 'suggested' | 'rejected'; band: string; reasons: string[]; flows: string[] }
export interface LinkInput { request: string; node: string; name: string; where: string[]; state: string; candidates: LinkSource[]; rejected: LinkSource[] }
export interface LinkStale { request: string; input: string; from: string; field: string; rejected: boolean; why: string }
export interface PageLinks { inputs: LinkInput[]; stale: LinkStale[] }

type LinkTone = '' | 'ok' | 'info' | 'warn'
// text is the chip on an input; count is how the summary counts it.
const LINK_STATES: Record<string, { text: string; count: string; tone: LinkTone }> = {
  wired: { text: 'a flow feeds it', count: 'fed by a flow', tone: 'ok' },
  confirmed: { text: 'confirmed', count: 'confirmed', tone: 'ok' },
  suggested: { text: 'suggested', count: 'with a suggestion', tone: 'info' },
  ambiguous: { text: 'several fit', count: 'with several that fit', tone: 'warn' },
  disagree: { text: 'flows disagree', count: 'where flows disagree', tone: 'warn' },
  nothing: { text: 'nothing known', count: 'with nothing known', tone: '' },
}
export const linkState = (state: string): { text: string; tone: LinkTone } => ({ text: LINK_STATES[state]?.text ?? state, tone: LINK_STATES[state]?.tone ?? '' })

/** One line over the inputs: how many, and how many are in each state, worst first. */
export function linksSummary(l: PageLinks): string {
  if (l.inputs.length === 0) return 'No request reads a value that has to come from somewhere else.'
  const counts = new Map<string, number>()
  for (const i of l.inputs) counts.set(i.state, (counts.get(i.state) ?? 0) + 1)
  const parts = Object.keys(LINK_STATES)
    .filter((k) => counts.get(k))
    .map((k) => `${counts.get(k)} ${LINK_STATES[k].count}`)
  return `${plural(l.inputs.length, 'input')}: ${parts.join(', ')}.`
}

/** Why a source is listed: for a suggestion how well it fits and why, for the rest what makes it a fact. */
export function candidateWhy(c: LinkSource): string {
  const reasons = c.reasons.join('; ')
  if (c.status === 'suggested') return `${c.band}: ${reasons}`
  if (c.status === 'wired' && c.flows.length) return `${plural(c.flows.length, 'flow')}: ${c.flows.join(', ')}`
  return reasons
}

/** What the table of names adds up to: how many are read and not defined, and how many are defined and not read. */
export function namesSummary(names: { state: string }[]): string {
  const undefinedNames = names.filter((n) => n.state === 'undefined').length
  const unused = names.filter((n) => n.state === 'unused').length
  const parts = [
    undefinedNames ? `${plural(undefinedNames, 'name')} read here but not defined` : '',
    unused ? `${unused} defined but never read` : '',
  ].filter(Boolean)
  return parts.length ? parts.join('; ') + '.' : 'Every name that is read is defined.'
}
