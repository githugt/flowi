// Shapes of the views Go publishes (see internal/bridge).
import type { TypeChoice } from './requesttype'

export interface TreeNode {
  id: string
  label: string
  kind: string
  method?: string
  /** A request: http, grpc, message, db or file; a flow: flow. */
  type?: string
  /** That in words: HTTP, gRPC, Async, Database, Data file, Flow. */
  typeName?: string
  /** "Collection / folder / subfolder": where a request, flow or folder lives. */
  where?: string
  /** A `broken` row: why the file could not be read, "unresolved git merge conflict (line 14)". */
  detail?: string
  /** What a folder's order calls it: the file or folder name ("" for rows that cannot be reordered). */
  name?: string
  draft?: boolean
  /** The Drafts try-out space: not a collection the person made. */
  scratch?: boolean
  /** Folders and groups: the tree they belong to, requests or flows. Requests drop only into the first. */
  tree?: string
  /** A request, flow or folder: its development status as it resolves (its own, else its folder's). */
  status?: StatusMark
  /** A request, flow or folder: the tags that apply to it, its own and its folders'. */
  tags?: string[]
  children?: TreeNode[]
}

/** A development status as it is drawn: next to a tree row and in an editor. */
export interface StatusMark {
  name: string
  /** One of the status colours, drawn from the theme token --st-<color>. */
  color: string
  icon: string
  /** An inherited status: the folder it comes from, as its path in the collection ("requests/auth"). */
  from?: string
  inherited?: boolean
  /** The collection has no status of this name (FLW-STATUS-001). */
  unknown?: boolean
}

export interface TagChoice {
  tag: string
  count: number
}

/** What the Tags and status editor shows for one request, flow or folder. */
export interface LabelsView {
  node: string
  kind: 'request' | 'flow' | 'folder'
  /** Its own tags, as written in its file. */
  tags: string[]
  /** Its own status; "" when it sets none and inherits. */
  status: string
  inherited?: StatusMark
  /** Tags the folders above add; shown, not removable here. */
  folderTags: string[]
  statuses: StatusMark[]
  suggest: TagChoice[]
  colors: string[]
  icons: string[]
}

export interface Tree {
  name: string
  /** Where workspace.yaml lives; "" when unknown. */
  folder: string
  roots: TreeNode[]
  environments: string[]
  /** By environment name; a name with the default colour is absent. */
  envColours: Record<string, string>
  /** The environments that ask before a request that changes data is sent. */
  protected: string[]
  selected: string
}

export interface Unit {
  id: string
  kind: 'request' | 'strip' | 'action' | 'container' | 'card' | 'folded'
  nodes: string[]
  types: string[]
  path: string
  x: number
  y: number
  w: number
  h: number
  parent?: string
  concurrent?: boolean
  collapsed?: boolean
  core?: number // a request block with attached actions: the index in nodes of the request itself
  cells?: { x: number; y: number; w: number; h: number }[] // …and where each of nodes is drawn, relative to the block
  above?: number // …and how far down its request sits (the stack above it)
  headW?: number // a container drawn as a card with its lanes to the right
  headH?: number // …and that card's own height (h covers its lanes too)
  boxed?: boolean // a loop: its steps are in a box under the card (headH is the card's height, h covers the box too)
  down?: boolean // …and they are stacked top to bottom, else in one row
  card?: boolean // drawn as a card: see Card.face and ports
  ports?: string[] // a card's control ports, top to bottom
}

export interface Edge {
  from: string
  to: string
  curve?: boolean
  needs?: boolean
  into?: boolean
  fail?: boolean
  outcome?: string // the named outcome of the step's request that takes the arrow
  fromStep?: string // the step an after_failure_of arrow names, when its card holds several
  goto?: boolean // a fail edge that is the step's on_error goto, not an arrow written on the step it leads to
  fromPort?: string // the card port it leaves from: done, fail, case-<n>, else
  down?: boolean // between two steps stacked in a loop's box: out of the right port, down beside the card, into the left of the next
}

export interface Lane {
  container: string
  index: number
  path: string
  x: number
  y: number
  w: number
  h: number
  portY: number
  label: string
  port?: string // the card port that feeds the lane (case-<n> or else)
}

/** The frame of a group of steps (see model.Node.Group): drawn behind its units, or as one block when folded. */
export interface GroupBox {
  id: string // its first step's id: the group is picked, folded and edited through it
  name: string
  colour?: string
  note?: string
  steps: string[]
  units: string[]
  parent?: string
  folded?: boolean // drawn as one block; its frame is that block
  foldable?: boolean // can be folded: not a group stacked in a loop's box
  x: number
  y: number
  w: number
  h: number
}

export interface Diagram {
  units: Unit[]
  edges: Edge[]
  lanes: Lane[]
  groups?: GroupBox[]
}

/** One hook that runs around a request step: before it (pre) or after its response (post). */
export interface HookTick {
  phase: 'pre' | 'post'
  level: string
  label: string
  state: string
}

/** One summary row of a card: an icon and a short phrase; it opens its editor in place. */
export interface FaceRow {
  key: string
  icon: string
  summary: string
  editor: string
}

/** A control port: where the flow goes on. tone is done, fail, case or else. */
export interface FacePort {
  id: string
  label: string
  tone: string
  /** The colour the port's outcome was given, and what it was described as. */
  color?: string
  description?: string
}

/** What a step's card shows (see internal/card). */
/** A mark in the header of a step that does not always run: a condition, a tolerated error, a limit, a concurrent step. */
export interface FaceGuard {
  glyph: string
  tip: string
}

export interface Face {
  badge: string
  /** What the badge is coloured as (the method, protocol, store or file format) when it is not the badge's own word. */
  verb?: string
  subline: string
  rows: FaceRow[]
  more: FaceRow[]
  ports: FacePort[]
  guards?: FaceGuard[]
}

export interface Card {
  title: string
  tip?: string // the tooltip of the title: the step's id when a name hides it, then its description
  subtitle: string
  hooks?: HookTick[] // a request step: the hooks that run around it
  face?: Face
  color?: string // the colour the person gave the step
  arrowStyle?: string // how the arrows leaving the step are drawn: 'curved', or absent for the default, square
  note?: string // the line the person put above the step: not a step, never run
  skipped?: boolean // this run leaves the step out
  skipNote?: string // on a step that reads from a skipped one: why it has no value
  break?: boolean // a debug session pauses before this step
  paused?: boolean // a debug session is waiting before this step now
}

/** What a value wire can say (see FlowService.WireChoices). */
export interface WireField {
  id: string
  label: string
  needsName?: boolean
}
export interface WireChoices {
  reason?: string
  outputs: string[]
  fields: WireField[]
}

export interface WireChild {
  name: string
  path: string
  sample: string
  branch: boolean
}

export interface WirePreview {
  ran: boolean
  found: boolean
  text: string
  children: WireChild[]
}

export interface Pair {
  key: string
  value: string
}

export interface Choice {
  id: string
  path: string
  label: string
  dep?: string
}

export interface Param {
  name: string
  kind: string
  doc: string
  required: boolean
  enum?: string[]
  default?: string
  value: string
  complex?: boolean
}

export interface Call {
  kind: 'request' | 'subflow'
  /** For a request step: the outcomes it has (its own, else its request's), whether they are its own, and the kind its rules are about. */
  outcomes?: { Name: string; When: string; Disabled: boolean; Color?: string; Description?: string }[]
  outcomesOwn?: boolean
  ruleKind?: string
  ref: string
  /** For a subflow step: the called flow's inputs and outputs, when it is in this collection. */
  inputs?: { name: string; type?: string; default?: string; required?: boolean }[]
  outputs?: { name: string; type?: string }[]
  choices: Choice[]
  version?: string
  /** The flowi overlay laid over the request's version, and the collection's to choose from. */
  overlay?: string
  overlays?: string[]
  /** The connection this step opens and keeps, the one it runs over, and whether it closes that one. */
  open?: string
  /** The opening step subscribes and returns; steps that run over the connection collect what arrives. */
  listen?: boolean
  /** The step's request receives and can be kept open, so "keep listening" is offered. */
  canListen?: boolean
  over?: string
  /** The connection names the flow's steps open: what "run over" can name. */
  connections?: string[]
  close?: boolean
  with: Pair[]
  headers?: Pair[]
  hooks?: string
}

export interface LaneForm {
  label: string
  when?: string
  empty: boolean
}

/** One value that passes between steps: `from` makes it, `to` reads it. */
export interface Use {
  from: string
  to: string
  name: string
  /** What the value is: from the last run, else what that output always is; empty when neither says. */
  type?: string
}

export interface DataEdge {
  from: string
  to: string
  label: string
}

/** One value of a set step: where it comes from (expr, literal, response, generate) and what that source needs. */
export interface ValueRow {
  name: string
  from: string
  value: string
  in: string
  path: string
  header: string
  cookie: string
  regex: string
  seed: string
  /** Where else the value is remembered: "", collection or global. */
  keep: string
}

export interface StepForm {
  id: string
  type: string
  group: string
  summary: string
  name: string
  description: string
  needs: string[]
  previous: string
  needChoices: string[]
  uses: Use[]
  usedBy: Use[]
  values?: ValueRow[] // a set step: what it writes
  when: string
  timeout: string
  /** A request, fetch, webhook or subflow step, which may have retries. */
  canRetry: boolean
  retries: string
  retryWait: string
  concurrent: boolean
  failMode: string
  failTarget: string
  steps: string[]
  attach: string
  attachAt: string
  attachTo: string[]
  attached: string[]
  call?: Call
  params: Param[]
  variables?: Pair[]
  varsHeading?: string
  intro?: string
  cases?: LaneForm[]
  branches?: LaneForm[]
}

export interface FlowForm {
  name: string
  description: string
  preferVersion: string
  inputs: Pair[]
  outputs: Pair[]
  maxConcurrency: string
  rateLimit: string
  onBranchError: string
}

/** One thing the step popup offers; mode picks a sibling kind that does the same job another way. */
export interface StepChoice {
  group: string
  name: string
  description: string
  type: string
  mode?: string
}

/** One declared input or output: Value is an input's default and an output's template. */
export interface IOItem {
  name: string
  type: string
  value: string
}

/** A step that reads something a skipped step would have made. */
export interface SkipProblem {
  reader: string
  skipped: string
  text: string
  required: boolean // false: the read has a default
}

/** What the open flow skips this time (kept with the open flow, not in the file). */
export interface SkipView {
  steps: string[]
  hold: boolean // skipped steps keep what the last run gave them
  problems: SkipProblem[]
}

/** The open flow's breakpoints and, while a debug session is paused, where (kept with the open flow, not in the file). */
export interface DebugView {
  breaks: string[]
  paused: string
  vars: { name: string; value: string }[]
  outputs: { step: string; values: { name: string; value: string }[] }[] // what the finished steps left; each value can be changed while paused
}

export interface PaletteEntry {
  type: string
  group: string
  summary: string
}

export interface Slot {
  list: string
  index: number
  x: number
  y: number
  h: number
  ok: boolean
  attach?: string // inside a request block: the request the step is drawn with
  side?: string // …and where around it: above, below, or "" beside it
  horizontal?: boolean // …a marker line w wide at (x, y) for a stack above or below the request
  w?: number
}

export interface RunView {
  running: boolean
  error?: string
  summary?: string
  /** The last run's seed, as text; absent before a run. */
  seed?: string
  /** The saved report of the run that last finished: what the run inspector reads. Absent before a run. */
  runId?: string
  statuses: Record<string, string>
  /** A step failed, errored or was aborted: Go's answer (vm.IsFailedStatus), not a comparison of the words here. */
  failed: boolean
  /** The steps that did, by id. */
  failedSteps: string[]
  results: Record<string, string>
  /** The steps the run skipped on purpose (by you, in the flow, or by their when): it went on past them. */
  through?: string[]
  /** The steps that ran, placed on the run's clock and ordered by start. */
  timeline: TimelineBar[]
}

/** A saved run laid out like the live one: what the Steps list and the Timeline need. */
export interface SavedRunView {
  statuses: Record<string, string>
  failed: boolean
  failedSteps: string[]
  results: Record<string, string>
  timeline: TimelineBar[]
}

/** One step of the last run: when it started and ended, in ms after the run began. */
export interface TimelineBar {
  step: string
  status: string
  startMs: number
  endMs: number
}

export interface VarUse {
  name: string
  writers: string[]
  readers: string[]
}

/** One table a data file request can read, with the statement that looks at it. */
export interface DataTableView {
  name: string
  file: string
  sheet?: string
  rows: number
  columns: { name: string; type: string }[]
  select: string
}

export interface VarsView {
  set: string[]
  secrets: string[]
  unset: string[]
  /** The variables as the last run ended (masked, one line each); empty before a run. */
  values: { name: string; value: string }[]
  /** Which steps write and read each variable, by step id. */
  uses: VarUse[]
}

export interface PartView {
  heading: string
  kind: 'lines' | 'table' | 'code'
  lines?: string[]
  rows?: Pair[]
  code?: string
  lang?: string
  collapsed?: boolean
}

export interface TestView {
  name: string
  detail?: string
  passed: boolean
}

export interface NodeData {
  step: string
  status: string
  /** The step failed, errored or was aborted (Go decides). */
  failed: boolean
  instances: number
  duration: string
  input: PartView[]
  output: PartView[]
  tests: TestView[]
  diags: string[]
  kind: string // request, messages or step: which tabs the output dock offers
  size?: string
  table?: TableView
  messages: { direction: string; text: string; lang?: string; at: string; body: string; key?: string; kind?: string; type?: string; partition?: number; offset?: number; sequence?: number; headers?: Pair[]; size?: number; hex?: string }[]
}

export interface HistoryRow {
  label: string
  status: string
  /** The run failed, errored or was aborted (Go decides). */
  failed: boolean
  id: string
  /** A run of the flow itself, not a part of it or a check: only those can be the last green run. */
  counted: boolean
}

/** Two saved runs compared in depth: the outputs of the steps that differ, line by line, and the variables that ended differently. */
export interface RunComparison {
  steps: Record<string, { kind: 'same' | 'add' | 'del'; text: string }[]>
  vars: { name: string; before: string; after: string; hadBefore: boolean; hadAfter: boolean }[]
}

export interface DiffView {
  step: string
  name: string
  before: string
  after: string
  gap: string
  changed: boolean
}

export interface Chip {
  kind: 'error' | 'needs' | 'warning' | 'disk' | 'unsaved'
  text?: string
  steps?: string[]
}

export interface FlowView {
  /** The saved path and the collection's name, as `flowi run <path> --collection <name>` takes them. */
  path: string
  collection: string
  selection: string[]
  chips: Chip[]
  onDisk: boolean
  needsDrop: boolean
  rev: number
  run: RunView
  skips: SkipView
  debug: DebugView
  start: Face
  end: Face | null
  inputs: IOItem[]
  outputs: IOItem[]
  vars: VarsView
  selected: string
  form: { step?: StepForm; flow: FlowForm }
  node: string
  name: string
  dirty: boolean
  canUndo: boolean
  canRedo: boolean
  undoLabel: string
  redoLabel: string
  error?: string
  diagram: Diagram
  cards: Record<string, Card>
  data: DataEdge[]
}

// Requests. The version keeps the Go field names (model.RequestVersion has no json tags).
export interface KV {
  Key: string
  Value: string
  Description: string
  /** Kept in the file but not sent (query parameters and headers only). */
  Disabled?: boolean
}

export interface Extraction {
  Name: string
  From: string
  Path: string
  Header: string
  Cookie: string
  Regex: string
  /** Where else the value is remembered for later sends: "", request, collection or global. */
  Keep: string
}

export interface RequestVersion {
  Label: string
  Name?: string
  Method: string
  URL: string
  Query: KV[] | null
  Headers: KV[] | null
  Body: { JSON: string; Text: string; File: string; Form: KV[] | null; Multipart: unknown[] | null; GraphQL?: { Query: string; Variables: string; Operation: string; ConnectionParams?: string; Receive?: { Count: number; Timeout: number; NoTimeout: boolean; Match: string } | null } | null }
  Extract: Extraction[] | null
  Assert: string[] | null
  /** The status the request is meant to answer with ("401", "4xx", "200, 404"); empty: any 2xx passes. */
  Expect?: string
  /** The named ways the request can end; null: success and failure. */
  Outcomes?: { Name: string; When: string; Disabled: boolean; Color?: string; Description?: string }[] | null
  Variables: KV[] | null
  /** Per-request send settings (timeout, redirects…); empty or null when none is set. */
  Settings?: Record<string, unknown> | null
  Docs: string
  Async?: unknown
  GRPC?: unknown
  Dataset?: unknown
}

export interface ResponseView {
  rev?: number // changes whenever anything else here does
  /** The send failed and left nothing of an answer: no status, body, messages or timing phases. */
  noReply?: boolean
  /** The send after this response was refused or failed without a response of its own: this is the previous one. */
  older?: boolean
  title: string
  at: string
  /** How long the send took and how big the body was; "" when not known. */
  took: string
  size: string
  /** How the response came: "HTTP/2 · gzip 12 KB → 340 KB · 2 redirects", and the redirect hops, one line each. */
  facts: string
  hops: string[]
  /** Why no body shows: a large body went to a file. */
  bodyNote?: string
  passed: boolean
  status: string
  code: string
  /** The HTTP status in words, and where a response that was not sent just now came from; "" otherwise. */
  reason: string
  origin: string
  sent: PartView[]
  received: PartView[]
  diags: string[]
  /** The checks (assert lines) this response judged; ones added or edited since are untried. */
  checks: string[]
  /** What the send itself said about each check it ran, in order. */
  checkResults: { line: string; verdict: string; note: string }[]
  /** What each extraction the send tried took from the response; one added or renamed after it is not listed. */
  extracted: { name: string; value: string; found: boolean }[]
  bodyJson?: unknown
  /** The body text of an XML response, for the tree and the multi-status list. */
  bodyXml?: string
  phases: { name: string; startMs: number; ms: number }[]
  messages: { direction: string; at: string; body: string; key?: string; kind?: string; type?: string; partition?: number; offset?: number; sequence?: number; headers?: Pair[]; size?: number; hex?: string }[]
  /** The rows of a dataset response, one value per column. */
  table?: TableView
  /** What the body is: none, json, xml, html, image, pdf, text or binary; "" for a response with no single body. */
  bodyKind: string
  contentType?: string
  /** A small picture as a data address, a small page's source, and the first bytes of a binary body as a hex dump. */
  bodyImage?: string
  bodyHtml?: string
  bodyHex?: string
  /** Why a failed send failed, in plain words (vm.Diagnosis); absent when it passed or the failure is not one Flowi can explain. */
  diagnosis?: Diagnosis
}

/** One thing a failed response can be fixed with (vm.Fix): the window decides whether the machinery for it is there. */
export interface DiagnosisFix {
  kind: 'set-header' | 'set-timeout' | 'set-value' | 'retry-at' | 'fresh-credential'
  label: string
  note?: string
  name?: string
  value?: string
}

/** A field the server rejected (vm.FieldError). `path` is its keys and indexes in the body ("items", "0", "qty"). */
export interface DiagnosisField {
  field: string
  message: string
  where: 'body' | 'query' | 'path' | 'header' | 'cookie'
  path: string[]
  fix?: DiagnosisFix
}

/** What a failed response means, the evidence for it and what could be done (vm.Diagnosis). */
export interface Diagnosis {
  kind: 'auth' | 'validation' | 'rate-limit' | 'media-type' | 'tls' | 'timeout' | 'refused' | 'dns'
  tone: 'bad' | 'warn'
  title: string
  sub: string
  evidence: string[]
  fields: DiagnosisField[]
  fixes: DiagnosisFix[]
  /** When a rate limit ends, RFC 3339; absent when the server did not say. */
  retryAt?: string
  /** The title and the evidence as plain lines. */
  reason: string[]
}

/** The rows of a dataset response: a value per column (a number, text, true or false, or null). */
export interface TableView {
  columns: string[]
  rows: unknown[][]
  rowCount: number
  /** The store had more rows than were kept. */
  truncated: boolean
}

/** A flowi overlay as the request screen lists it. */
export interface FlowiOverlayInfo {
  name: string
  description: string
  /** Changes every request using the overlay gets. */
  shared: number
  /** Changes only this request gets, on top. */
  own: number
  used: boolean
}

/** A flowi overlay written as OpenAPI Overlays, one per kept spec it changes. */
export interface SpecExport {
  documents: { spec: string; file: string; yaml: string; requests: string[] }[]
  /** What the OpenAPI Overlays leave out, one sentence each. */
  notCarried: string[]
}

/** What saving the working copy as a flowi overlay would store. */
export interface FlowiOverlayDiff {
  ops: { index: number; summary: string }[]
  /** Parts of the edit an overlay cannot hold. */
  unsupported: string[]
  names: string[]
  /** The overlay laid over the request now. */
  open: string
}

export interface ConnectionInfo {
  busy: boolean
  /** ok, failed or unsupported; empty when it has not been tried since the server or credentials changed. */
  status: '' | 'ok' | 'failed' | 'unsupported'
  target?: string
  detail?: string
  tookMs: number
}

/** What the editor shows about a GraphQL body besides its text (see vm.GraphQLInfo). */
export interface GraphQLInfo {
  operations: { kind: 'query' | 'mutation' | 'subscription'; name: string }[]
  /** The kind of the operation that will run; empty when it cannot be told. */
  kind: '' | 'query' | 'mutation' | 'subscription'
  problem: string
  variablesProblem: string
  /** Only a query may be sent with GET. */
  getOK: boolean
}

export interface RequestView {
  needsDrop: boolean
  flowiOverlay: string
  flowiOverlays: FlowiOverlayInfo[]
  flowiOverlayNotes: string[]
  /** The header and query rows the chosen overlays set. */
  flowiOverlayMarks: { section: 'header' | 'query'; key: string; overlay: string }[]
  node: string
  name: string
  path: string
  kind: 'http' | 'async' | 'grpc' | 'dataset'
  /** The id of its type in `types`: http, grpc, async:ws, db:postgres, file:csv. */
  type: string
  types: TypeChoice[]
  verb: string
  versions: string[]
  versionNames: string[]
  selected: string
  default: string
  replayPath: string
  dirty: boolean
  onDisk: boolean
  error?: string
  current: RequestVersion
  fullUrl: string
  /** The connection the address starts with ('' for none). */
  linkedWith?: string
  hookChain: string[]
  bodyKind: 'none' | 'text' | 'form' | 'file' | 'graphql'
  bodyFormat: 'json' | 'xml' | 'yaml' | 'raw'
  /** The parts of a multipart form body: text, or a file by its path. */
  parts: { name: string; file: boolean; value: string; contentType: string }[]
  /** Set when the JSON body is a JSON-RPC 2.0 call: its method and id (empty for a notification). */
  jsonrpc?: { method: string; id: string }
  multipart: boolean
  /** kind is none, bearer, basic, other, "scheme:<type>" for an auth block, or "use" for a named authentication (use is its name). */
  auth: { kind: string; value: string; fields: AuthField[]; schemes: { id: string; label: string }[]; use: string; named: { id: string; label: string }[]; useMissing: boolean; default: string; defaultNote: string; preview: AuthPreview }
  sending: boolean
  /** While sending: where the request is (dns, connect, tls, waiting, receiving); "" when not known. */
  sendPhase?: string
  sendError?: string
  response?: ResponseView
  /** In the echo of an edit of the body's text: the field ('json' or 'text') whose text was left out, because the window sent it. See lib/bodyecho. */
  bodyKept?: 'json' | 'text'
  responseKept?: number // in an update: the rev of the response left out because it was sent before
  async?: AsyncInfo
  grpc?: GRPCInfo
  dataset?: DatasetInfo
  /** For a GraphQL body: its operations, the one that runs and what is wrong with the query or the variables. */
  graphql?: GraphQLInfo
  /** For a message or database request: the Test connection button and what its last use found. */
  connection?: ConnectionInfo
  pipeline: { kind: string; title: string; detail: string; method?: string; tip?: string; state: string; reason?: string; ms: number }[]
  showingHistory: boolean
  /** This request's sends of the session, newest first, for the response picker. */
  exchanges: { id: number; label: string; version?: string; current: boolean }[]
  inScratch: boolean
  live: { direction: string; at: string; body: string; key?: string; kind?: string; type?: string; partition?: number; offset?: number; sequence?: number; headers?: Pair[]; size?: number; hex?: string }[]
  snippet: { format: string; formats: string[]; exclude: boolean; secrets?: boolean; text: string; error?: string }
}

export interface Prompt {
  title: string
  label: string
  initial: string
  protocols?: Choice[]
}

export interface MenuEntry {
  action: string
  label: string
  prompt?: Prompt
  confirm?: string
  /** A delete that leaves flow steps pointing at nothing names that on the question's title and its button. */
  confirmTitle?: string
  confirmAction?: string
  guard?: string
  /** 'move': the window asks where with the Move dialog. */
  dialog?: string
}

/** A place requests can be moved to: a collection, or a request folder in one. */
export interface MoveTarget {
  row: string
  label: string
  depth: number
  draft?: boolean
}

export interface EnvRow {
  name: string
  value: string
  secret: boolean
  secretSet: boolean
  override: boolean
  /** How the value is read: "" text, number, boolean or json (an object or list). */
  kind: '' | 'number' | 'boolean' | 'json'
}

export interface EnvView {
  node: string
  name: string
  rows: EnvRow[]
  /** "" for the default. */
  colour: string
  /** Ask before a request that changes data is sent with this environment. */
  protected: boolean
  colours: string[]
  /** The environment this one builds on, or "". */
  extends: string
  /** The environments it may build on. */
  bases: string[]
  dirty: boolean
  onDisk: boolean
  needsDrop: boolean
  error?: string
}

export interface LogLine {
  at: string
  level: string
  step: string
  message: string
  tone: string
  /** The flow's tree node when the line is about one of its steps (an Output step's text, a digest). */
  flow?: string
  /** That step's id: clicking the line selects it on the flow's canvas. */
  stepId?: string
}

/** What a problem can be ignored by: its file, its host, its whole collection. */
export interface ProblemIgnore {
  collection: string
  name: string
  file: string
  kind: 'request' | 'flow' | 'description' | 'file'
  host?: string
}

export interface ProblemRow {
  severity: string
  code: string
  message: string
  where: string
  node?: string
  /** Absent for a problem that cannot be ignored: an error, or what a send reported. */
  ignore?: ProblemIgnore
}

export interface LogSection {
  title: string
  lines: LogLine[]
}

/** The log lines added since the window last heard ("panelslog"): from is the window's `logSeq`, to is its next one. */
export interface LogAppend {
  from: number
  to: number
  /** A first section with no title carries on the log's last one. */
  sections: LogSection[]
}

export interface Panels {
  log: LogSection[]
  /** How many log lines were ever added: where the next "panelslog" event must start. */
  logSeq: number
  problems: ProblemRow[]
  summary: string
  history: { id: number; title: string; at: string; node: string; detail?: string }[]
  /** What opening the workspace found ("" when nothing); its rows are among problems. */
  opening: string
}

export interface SettingView {
  name: string
  description: string
  kind: 'string' | 'bool' | 'int' | 'duration' | 'enum' | 'list'
  enum?: string[]
  value: string
  source: string
  userSet: boolean
  problem?: string
  /** The built-in value as text, and the bounds of a whole number (max 0: none). */
  default?: string
  min?: number
  max?: number
}

export interface SettingsView {
  groups: { name: string; fields: SettingView[] }[]
  appearance: {
    theme: string
    accent: string
    /** orange, violet, emerald, cyan or outline: the colour of the Send button. */
    sendButton: string
    requestLayout: string
    /** simple or advanced: how much the window shows (appearance.view). */
    view?: string
    /** The Simple | Advanced switch is in the tab bar (appearance.view_switch). */
    viewSwitch?: boolean
    density: string
    font: string
    /** The font of URLs, code and values; "" for the system monospace. */
    monoFont?: string
    fontSize: number
    /** Secrets are blurred on screen (ui.hide_sensitive). */
    hideSensitive?: boolean
    /** The palette of the custom theme, when its file reads; customProblem says why it does not. */
    custom?: { base: 'dark' | 'light'; vars: Record<string, string>; rainbow: string[] }
    customProblem?: string
  }
}

/** A file that writes {{secret.name}}: node opens it (empty for an authentication). */
export interface SecretUseView {
  kind: string
  label: string
  node: string
}

export interface SecretsView {
  /** Whether the vault is open, and when it locks by itself. */
  vault: { exists: boolean; unlocked: boolean; prompts: boolean; autoLockSeconds: number; locksInSeconds: number }
  secrets: { environment: string; name: string; state: 'missing' | 'stored' | 'overridden'; usedBy: SecretUseView[] }[]
  error?: string
  /** Values shown in this session. */
  reveals: number
}

export interface ManagerView {
  collections: { id: string; name: string; path: string; missing: boolean; draft: boolean; deps: { name: string; repo: string; mounted: boolean }[] }[]
  error?: string
}

export interface ImportView {
  /** What the source was recognised as ("OpenAPI 3.1.0"), when the kind was set from it. */
  detected?: string
  kinds: { id: string; label: string; source: 'file' | 'folder' | 'paste'; overlay: boolean }[]
  kind: string
  file: string
  paste: string
  /** The source is text the window handed over: no file to choose. */
  pasted: boolean
  collections: Choice[]
  collection: string
  /** The folder of the collection the import goes into ("demo/websocket"), "" for the top. */
  folder: string
  /** Where it goes in words: "Shop / demo / websocket". */
  target: string
  /** The row of the Import into dialog for the target. */
  targetRow: string
  /** A preview is being made now. */
  previewing: boolean
  /** There is a source to read. */
  canPreview: boolean
  /** What a preview still needs, "" when nothing: shown where the preview will be. */
  waiting: string
  previewed: boolean
  summary: string
  files: { rel: string; exists: boolean; remove: boolean; kind: string; name: string; status: string }[]
  items: { name: string; skipped: boolean; problems: { severity: string; text: string; hint?: string; where?: string; excerpt?: string[] }[] }[]
  lossy: string[]
  skipped: number
  existing: number
  canImport: boolean
  error?: string
  done?: string
  /** What the last import did apart from writing: what it kept because it exists, what it replaced. */
  notes: string[]
  /** What it did as a matter of course, such as the copy of the document it kept. */
  details: string[]
  /** How many requests, flows and the like the last import wrote. */
  wrote: number
}

export interface ScheduleView {
  name: string
  flow: string
  collection: string
  cron: string
  env: string
  inputs: string
  tz: string
  disabled: boolean
  /** Where `flowi serve` tells when a run fails: an http(s) webhook, or env:NAME; empty tells nobody. */
  onFailure: string
  onSuccess: string
  flowLabel: string
  /** The steps of that flow marked Skip: every run of it, this schedule's included, leaves them out. */
  skips: number
  /** The cron in words, "" when it is not a common pattern. */
  when: string
  /** When it fires next (RFC 3339); "" when disabled. */
  nextAt: string
  /** Minutes from the moment the view was made to each firing in the next 24 hours. */
  fires: number[]
  /** The tree node of the flow it runs, "" when none matches. */
  node: string
  /** How that flow's newest run went in this schedule's environment; null when it has none. */
  last: ScheduleLast | null
  /** What the environment lacks for the next run, one phrase each ("region (not defined)"). */
  needs: string[]
  /** The environment `needs` was worked out for: the schedule's own, or the default when it names none. */
  needsEnv: string
  /** Why nothing was checked ("" when something was, or when the schedule is off). */
  needsNote: string
  /** The newest runs of the flow in this environment, oldest first, at most 14: the strip on the row. */
  history: ScheduleMark[]
  /** The flow is running in this window now. */
  running: boolean
}

/** One run on a schedule's strip. */
export interface ScheduleMark {
  run: string
  /** passed, failed, error, cancelled, aborted, unfinished or running. */
  status: string
  /** When it started, local time. */
  at: string
}

/** How a flow's newest run went, as Go words it. */
export interface ScheduleLast {
  status: string
  /** It went wrong: failed, error, aborted, or unfinished (its report records no ending). */
  bad: boolean
  /** The run's id, to open it in the run inspector. */
  run: string
  /** When it started, local time ("2026-10-22 03:00"). */
  at: string
  /** "6 m 12 s"; "" when no time was kept. */
  took: string
  /** Who started it: "schedule nightly", "app", "trigger ci"; "" when the report does not say. */
  trigger: string
  env: string
}

/** What the schedule editor shows under the cron line as it is typed. */
export interface CronPreview {
  words: string
  next: string[]
  error: string
}

export interface SchedulesView {
  runner: { state: 'stopped' | 'starting' | 'running' | 'stopping'; error?: string; notes: string[]; upcoming: { name: string; at: string }[]; triggerAddr: string }
  schedules: ScheduleView[]
  flows: { label: string; collection: string; flow: string }[]
  environments: string[]
  triggerAddr: string
  hasToken: boolean
  error?: string
}

export type ForwardMode = '' | 'pass' | 'save'

export interface ForwardTarget { base: string; problem?: string; requests: number }

export interface ForwardPreview { env: string; targets: ForwardTarget[] }

export interface ReplayerView {
  state: 'stopped' | 'starting' | 'running' | 'stopping'
  addr: string
  error?: string
  notes: string[]
  form: { addr: string; latency: string; sequence: boolean; cors: boolean; forward: ForwardMode; forwardTo: string; forwardOnly: string; env: string; recordTo: string; recordFolder: string; recordHar: string; faultErrorPercent: string; faultStatus: string; faultDropPercent: string; faultJitter: string }
  targets: { id: string; label: string; path?: string }[]
  traffic: { seq: number; at: string; method: string; path: string; status: number; match: string; request: string; duration: string; remote: string; version: string; example: string; source: string; delay: string }[]
  /** What this run saved as new requests; count is 0 when nothing was saved. */
  recorded: { count: number; requests: string[]; target: string }
}

export interface TrashView {
  items: { id: string; kind: 'request' | 'flow' | 'folder' | 'collection'; name: string; path: string; at: string; deleted: boolean; from: string; lands: string; landsNote: string }[]
  after: string
  error?: string
}

/** What an authentication adds to a request, as an example (Go: bridge.AuthPreviewView). */
export interface AuthPreview {
  /** The lines it puts on the request: "x-api-key: {{secret.name}}". */
  lines: string[]
  /** What else happens: a token is fetched, the request is sent twice. */
  note: string
}

/** One parameter of an auth scheme, as a form shows it. */
export interface AuthField {
  name: string
  value: string
  /** A credential: written as {{secret.name}}. */
  secret: boolean
  /** The scheme has this parameter. */
  known: boolean
  /** Plain words for the parameter, "" to show its name. */
  label?: string
  /** What it is for. */
  help?: string
  /** The allowed values, when they are a short fixed list. */
  options?: string[] | null
  /** What the engine uses when it is left empty. */
  default?: string
  /** What an empty value means, shown while it is empty. */
  emptyNote?: string
  /** A {{secret.name}} offered for an empty credential. */
  suggest?: string
}

/** An authentication a collection keeps under a name. */
export interface NamedAuth {
  key: string
  collection: string
  collectionName: string
  name: string
  description: string
  /** "scheme:<type>". */
  scheme: string
  schemeLabel: string
  fields: AuthField[]
  /** The requests that use it. */
  uses: string[]
}

/** One thing a flow authentication would put on a request; the value is masked. */
export interface FlowTrialItem {
  where: string
  name: string
  value: string
}

/** What trying a flow authentication found (AuthsService.Try). */
export interface FlowTrial {
  ok: boolean
  items: FlowTrialItem[]
  /** RFC 3339; empty when the sign-in is used until the server refuses it. */
  expires: string
  detail: string
  tookMs: number
}

/** An OAuth token the app holds; never the token itself. */
export interface TokenView {
  id: string
  /** What it is for: the grant, the token endpoint's host, the client id and the scope. */
  label: string
  /** "Signed in until 14:32, 4 Mar", or what the next send will do about an expired one. */
  status: string
  expired: boolean
  /** Kept in the vault, so it survives a restart. */
  stored: boolean
  expires: string
}

export interface AuthsView {
  auths: NamedAuth[]
  collections: Choice[]
  schemes: { id: string; label: string }[]
  /** The empty fields of each scheme, by "scheme:<type>". */
  forms: Record<string, AuthField[]>
}

export interface BlueprintsView {
  blueprints: {
    key: string
    collection: string
    collectionName: string
    name: string
    path: string
    description: string
    kind: 'flow' | 'post-hooks' | 'pre-hooks'
    params: { name: string; description: string; type: string; default: string }[]
    nodes: number
    /** The top-level steps: a name, the step type and its first setting. */
    steps: { name: string; type: string; detail: string }[]
    /** Where it is listed: the kind of request whose default it is, other hooks, or flow templates. */
    group: 'http' | 'async' | 'grpc' | 'dataset' | 'hooks' | 'flow'
    /** A collection's own version of a built-in default: deleting it brings the built-in back. */
    replacesDefault?: boolean
    /** Shipped with Flowi: new requests start with it unless requests.seed_blueprint names others. */
    builtIn?: boolean
  }[]
  collections: Choice[]
}

export interface UsedByView {
  rows: { header?: string; text: string; detail?: string; opens: boolean; flow?: string; node?: string; row?: string }[]
  error?: string
}

export interface CookiesView {
  cookies: { key: string; name: string; value: string; domain: string; path: string; expires: string; secure: boolean; httpOnly: boolean }[]
  error?: string
}

export interface AsyncBlock {
  Protocol: string
  Server: string
  Channel: string
  Send: { Body: { JSON: string; Text: string; File: string; Form: KV[] | null; Multipart: unknown[] | null }; Headers: KV[] | null } | null
  Receive: { Count: number; Timeout: number; NoTimeout: boolean; Match: string } | null
  Binding: KV[] | null
}

export interface AsyncInfo {
  protocols: Choice[]
  modes: string[]
  mode: string
  bindings: string[]
  credentials: string[]
  /** The protocol signs in with an auth block (WebSocket, SSE): it has an Auth section, not Credentials. */
  auth: boolean
  /** A cloud service: signs in with the provider's own lookup, or the credentials written in the request. */
  cloud: boolean
  headersAreConnection: boolean
  /** What this protocol's server box shows as its placeholder, and the second box's name and placeholder. */
  serverExample: string
  channelLabel: string
  channelHint: string
  block: AsyncBlock
}

export interface GRPCBlock {
  Server: string
  Method: string
  Body: { JSON: string; Text: string }
  Proto: string[] | null
  Import: string[] | null
  Receive: { Count: number; Timeout: number; NoTimeout: boolean; Match: string } | null
  /** Over gRPC-Web: an HTTP POST to a proxy at an http(s) address; needs .proto files. */
  Web?: boolean
}

/** A method of a gRPC request's schema. */
export interface GRPCMethod {
  full: string
  service: string
  name: string
  clientStream: boolean
  serverStream: boolean
  input: string
  output: string
}

/** What a dataset request runs: one read-only query, with its values sent apart from the statement. */
export interface DatasetBlock {
  Driver: string
  Server: string
  Query: string
  Params: string[] | null
  /** The most rows kept; 0 is the default. */
  Limit: number
  /** This query may change data: the read-only guards are off for it. */
  Writes?: boolean
}

export interface DatasetInfo {
  block: DatasetBlock
  drivers: { id: string; label: string }[]
  /** The server box's placeholder for the driver. */
  serverExample: string
}

export interface GRPCInfo {
  block: GRPCBlock
  methods: GRPCMethod[]
  methodsError?: string
  streams: boolean
  streamsKnown: boolean
  source: 'files' | 'reflection'
}

export interface HooksView {
  request: string
  pre: string
  post: string
  /** The message hooks run for each message a message request keeps; shown for requests that receive messages. */
  message: string
  othersPre: number
  othersPost: number
  othersMessage: number
  showMessage: boolean
  dirty: boolean
  blueprints: Choice[]
}

/** One row of a Dropdown. */
export interface DropOption {
  value: string
  label: string
  icon?: string // a name known to Icon
  tone?: string // a verb whose colour the label is drawn in
  dot?: boolean // the "configured" dot
  count?: number // how many entries it holds: shown as a badge in place of the dot
  detail?: string
  separator?: boolean
  disabled?: boolean
}

/** The pop-up that says what an expression field can read. */
export interface ExprHelpView {
  title: string
  intro: string
  names: { name: string; what: string; example: string }[]
  tools: { name: string; what: string; example: string }[]
  generators: { name: string; what: string; example: string }[]
  examples: string[]
}

/** Where the collection of a tab lives (the footer). */
/** What the footer's Details tab shows for the tab in front. */
export interface DetailsView {
  kind: string // request, flow or ""
  title: string
  rows: { label: string; value: string }[]
}

export interface LocationView {
  name: string
  path: string
  branch: string
  scratch: boolean
  /** The collection's id; '' for the Drafts and for a tab with no collection. */
  collection: string
}

/** A response kept for a request: a saved response or a pinned example. */
export interface StoredView {
  kind: 'saved' | 'example'
  version: string
  name: string
  status: number
  at: string
  size: number
}

/** A variable a request uses that nothing defines yet. name is "" for an unknown {{$generator}}. */
export interface MissingVar {
  expr: string
  name: string
  secret: boolean
}

/** What a send of a request would lack, for the selected environment ("" when none). */
export interface MissingView {
  environment: string
  vars: MissingVar[]
}

/** Environments a mounted collection ships that the workspace does not have yet. */
export interface EnvOffer {
  collection: string
  name: string
  environments: string[]
}

/** The kept spec a request comes from (spec "" for none) and the fields its overlays set. */
export interface SpecOrigin {
  spec: string
  name: string
  collection: string
  fields: { section: 'docs' | 'body' | 'query' | 'header'; key: string; file: string }[]
}

/** What saving a request version to its spec's overlay would write. */
export interface OverlayPreview {
  spec: string
  edits: string
  changes: { what: string; target: string; saved: boolean }[]
  notCarried: { what: string; why: string }[]
}

/** A spec kept in a collection, with its overlays (the edits overlay last). */
export interface KeptSpec {
  name: string
  spec: string
  overlays: string[]
}

/** One text of the API or of an operation of a kept description. */
export interface SpecTextField {
  name: string
  value: string
  original: string
  edited: boolean
}

/** The editable texts of the API ("info") or of one operation ("METHOD /path"). */
export interface SpecText {
  item: string
  label: string
  operationId: string
  fields: SpecTextField[]
}

/** The preview of Update from spec. */
export interface SpecUpdate {
  spec: string
  added: string[]
  changed: string[]
  removed: string[]
  notes: string[]
  source: string
  checked: boolean
  breakages: BreakageView[]
}

/** The flow and the flows it calls as one standalone Arazzo document. */
export interface StandaloneView {
  text: string
  /** What had no Arazzo equivalent, one sentence each. */
  notes: string[]
  /** The flow has edits the document does not show: it is made from the saved flow. */
  unsaved: boolean
}

// The checks: how much of the API descriptions the flows use, and what a changed description would break.
export interface OperationView {
  collection: string
  request: string
  version: string
  used: string[]
  statuses: { status: number; seen: boolean }[]
  read: string[]
  unread: string[]
}

export interface CoverageView {
  operations: OperationView[]
  operationsUsed: number
  operationsTotal: number
  statusesSeen: number
  statusesTotal: number
  fieldsRead: number
  fieldsTotal: number
}

export interface BreakageView {
  request: string
  version: string
  where: string
  reason: string
  reads: { expr: string; why: string }[]
}

export interface SpecChangeView {
  spec: string
  broken: boolean
  breakages: BreakageView[]
}

// The tools of an open flow beyond Run.
export interface ChecksChoices {
  envs: string[]
  overlays: string[]
  inputs: string[]
  steps: string[]
}

export interface RequestMatrixChoices {
  envs: string[]
  overlays: string[]
  names: string[]
}

export interface MatrixDimView {
  name: string
  values: string[]
}

export interface MatrixView {
  dims: MatrixDimView[]
  cells: { labels: string[]; status: 'passed' | 'failed' | 'error' | 'cancelled'; why?: string; detail?: string }[]
  passed: number
  total: number
  cancelled: boolean
}

export interface AccessView {
  owner: string
  steps: { id: string; owner: number; attempts: { identity: string; status: number; verdict: 'denied' | 'allowed' | 'unclear' }[] }[]
  exposed: boolean
  /** When the check ran, "2006-01-02 15:04" in local time; "" when there is none. */
  checked: string
}

export interface DriftView {
  runStatus: string
  failing: boolean
  /** The command that runs this check from a script or CI. */
  ci: string
  /** What accepting did, when worth saying. */
  note?: string
  requests: {
    request: string
    version: string
    status: number
    noSchema: boolean
    /** Its schema was brought up to date from this check. */
    accepted: boolean
    differences: { path: string; kind: 'new' | 'missing' | 'changed'; detail?: string; fails: boolean }[]
  }[]
}

export interface SequenceView {
  title: string
  hosts: string[]
  steps: { kind: 'call' | 'reply' | 'note'; host: number; text: string; failed: boolean }[]
  mermaid: string
}

/** What a replayed call carried and was answered with (credential values masked), fetched when its row is opened. */
export interface CallView {
  seq: number
  captured: boolean
  sent: CallPart
  got: CallPart
}
export interface CallPart {
  headers: { name: string; value: string }[]
  body: string
  truncated: boolean
}

/** One group of environments (EnvGroupView in the bridge); name "" is the default group. */
export interface EnvGroup {
  name: string
  label: string
  count: number
}

/** The environments of one group side by side (EnvCompareView in the bridge). */
export interface EnvCompareView {
  group: string
  groups: EnvGroup[]
  envs: string[]
  rows: {
    name: string
    cells: { state: 'set' | 'inherited' | 'missing' | 'secret' | 'secret-unset'; value: string; kind: string; source: string }[]
    differs: boolean
    kindsDiffer: boolean
    gaps: number
  }[]
  notes: string[]
  error?: string
}

/** One environment on the Manage environments screen (ManagedEnvView in the bridge). */
export interface ManagedEnv {
  name: string
  file: string
  /** As the file holds them: the named groups, sorted, and "default" when it is in the default group too; none means the default group alone. */
  groups: string[]
  colour: string
  base: string
  protected: boolean
  vars: number
  warning: string
}

/** The Manage environments screen (EnvManageView in the bridge). */
export interface EnvManageView {
  envs: ManagedEnv[]
  groups: EnvGroup[]
  /** The colours an environment can be marked with. */
  colours: string[]
}

/** How a change to environment files ended (EnvMoveView in the bridge): a move between groups or a new colour): refused names an environment whose file has comments. */
export interface EnvMoveView {
  refused: string
}

/** What hovering a {{variable}} chip shows (bridge.VariableHintView). */
export interface VariableHint {
  text: string
  known: boolean
  /** Where a click on an unset chip adds the variable; empty when there is nothing to add. */
  environment: string
  name: string
  secret: boolean
}

/** What the sidebar remembers for this person (Go: bridge.SidebarView). */
export interface SidebarMemory {
  /** The tree rows of the starred collections, in the order they were starred. */
  favourites: string[]
  /** The requests and flows opened last, newest first. */
  recent: { id: string; label: string; kind: string; method?: string; type?: string; typeName?: string; where?: string }[]
}

/** What the sidebar shows beside an environment: whether sends use it, and what is unresolved in it (Go: bridge.EnvStateView). */
export interface EnvState {
  file: string
  name: string
  active: boolean
  issues: { brief: string; hint: string }[]
}

/** The card shown when the pointer rests on a row (Go: bridge.HoverView). */
export interface HoverCardView {
  title: string
  kind: string
  verb?: string
  where?: string
  targetLabel?: string
  target?: string
  description?: string
  facts: { label: string; value: string }[]
  problems: { severity: string; code?: string; message: string; hint?: string }[]
  moreProblems?: number
}

/** A GraphQL server's schema as the query box completes from it (RequestService.IntrospectGraphQL). */
export interface GraphQLSchemaView {
  query: string
  mutation: string
  subscription: string
  types: Record<string, GQLTypeView>
  directives: GQLDirective[]
}

export interface GQLDirective {
  name: string
  description?: string
  args: GQLArg[]
}

export interface GQLTypeView {
  kind: string
  description?: string
  fields: GQLField[]
  values: GQLEnumItem[]
}

export interface GQLField {
  name: string
  description?: string
  /** As written: [Order!]! */
  type: string
  /** The named type at its core: Order. */
  of: string
  args: GQLArg[]
}

export interface GQLArg {
  name: string
  description?: string
  type: string
}

export interface GQLEnumItem {
  name: string
  description?: string
}

/** A message of a connection kept open from a request's screen. */
export interface LiveMessageView {
  seq: number
  direction: string
  at: string
  type: string
  body: string
  binary: boolean
  size: number
  cut: boolean
}

/** The connection a message request keeps open (RequestService.LiveState and the "live" event). */
export interface LiveView {
  node: string
  /** The list is held still; `waiting` messages came meanwhile and show on resume. */
  paused?: boolean
  waiting?: number
  /** Received messages not seen yet: cleared while the tab is in front. */
  unread?: number
  /** idle, connecting, open or ended. */
  state: string
  error: string
  target: string
  canSend: boolean
  /** The message the request itself would send: the composer starts with it. */
  prefill: string
  /** Older messages no longer held. */
  dropped: number
  messages: LiveMessageView[]
}

/** One way a request of a shape can end, as the outcome picker lists it (vm.ExampleOutcome). */
export interface ExampleOutcome {
  key: string
  label: string
  tone: 'ok' | 'warn' | 'bad'
  status: number
  noBody?: boolean
  note?: string
}

/** What the Examples tab says for one shape of request: its outcomes, scenarios and words (vm.ExampleKind). */
export interface ExampleKind {
  shape: string
  outcomes: ExampleOutcome[]
  ok: string
  outcomeLabel: string
  scenarios: string[]
  served: boolean
  callCard: boolean
  callTitle: string
  callNoun: string
  conditions: boolean
  answerTitle: string
  bodyTab: string
  headersTab: string
  noHeaders: boolean
  more: '' | 'delay' | 'delivery'
  blank: string
  fieldWord: string
  savedNouns: string[]
  fromLabel: string
  ready: string
  tryTitle: string
  tryIn: string
  defaultText: string
  defaultHelp: string
  echo: boolean
  table: boolean
  schemaPart: string
}

export interface ExampleRow {
  name: string
  title: string
  scenario: string
  outcome: string
  outcomeLabel: string
  tone: 'ok' | 'warn' | 'bad'
  default: boolean
  used: string
  preview: string
  size: number
  problem?: string
  schema?: '' | 'inferred' | 'matches' | 'problems'
  problems?: number
}

export interface SavedRow {
  version: string
  name: string
  outcomeLabel: string
  tone: '' | 'ok' | 'warn' | 'bad'
  at: string
  size: number
  drift?: string
  problems?: number
}

export interface ExamplesList {
  kind: ExampleKind
  examples: ExampleRow[]
  saved: SavedRow[]
  defaultLabel: string
}

/** How a condition tests its field (lib/examplefile): presence, equality, containment, a regular expression, or a JSONPath in a JSON body. */
export type ExampleTest = 'missing' | 'present' | 'equals' | 'contains' | 'regex' | 'jsonpath'

export interface ExampleWhen {
  path: string
  test: ExampleTest
  value: string
  /** The JSONPath the jsonpath test reads, such as $.items[0].id; undefined for the other tests. */
  expr: string | undefined
}

/** An example as the editor holds it (vm.ExampleDoc). */
export interface ExampleDoc {
  name: string
  version: string
  title: string
  scenario: string
  outcome: string
  default: boolean
  when: ExampleWhen[]
  callBody: string
  headers: { name: string; value: string }[]
  body: string
  delayMs: number
  count: number
  everyMs: number
}

export interface ExampleEdit {
  doc: ExampleDoc
  kind: ExampleKind
  /** When the example answers, in words, as it is saved. */
  used: string
}

export interface SchemaRow {
  path: string
  type: string
  format?: string
  seen: number
  total: number
  required: boolean
}

export interface SchemaChange {
  kind: 'add' | 'del' | 'type' | 'loose' | 'tight'
  path: string
  detail: string
}

export interface SchemaProblem {
  from: string
  message: string
  saved?: boolean
  name?: string
  version?: string
  unknown?: string
}

/** The Schema panel of an example (vm.SchemaView). */
export interface ExampleSchema {
  available: boolean
  why?: string
  title: string
  inferred: SchemaRow[]
  specified: SchemaRow[]
  hasSpec: boolean
  impact: SchemaChange[]
  problems: SchemaProblem[]
  drift: Record<string, string>
  examples: number
  saved: number
  newFields: boolean
  table: boolean
  body: { kind: 'json' | 'text' | 'empty' | 'invalid'; message?: string }
  draftProblems: number
}

export interface ExampleTry {
  steps: { mark: 'yes' | 'no' | 'none'; text: string }[]
  found: boolean
  name: string
  title: string
  status: number
  label: string
  tone: '' | 'ok' | 'warn' | 'bad'
  why: string
  body: string
  delayMs: number
}

export interface FeedRow {
  collection: string
  path: string
  badge: string
  shape: string
  node: string
  request: string
  examples: { label: string; tone: 'ok' | 'warn' | 'bad'; default: boolean }[]
  saved: number
  state: 'ready' | 'can_generate' | 'needs' | 'kept'
}

/** What the replayer can serve (vm.FeedView). */
export interface ExamplesFeed {
  rows: FeedRow[]
  http: number
  ready: number
  missing: number
  generable: number
}

/** A named service. A request that uses it holds the address as text and notes the name. */
export interface NamedConnection {
  name: string
  description: string
  url: string
  auth: string
  /** The requests that use it; filled in by Go, ignored when saving. */
  uses: string[]
}

/** The connections of one place: the workspace ('workspace'), or a collection. */
export interface ConnectionScope {
  scope: string
  label: string
  connections: NamedConnection[]
  /** The named authentications a connection here can name. */
  auths: string[]
}

export interface ConnectionsView {
  scopes: ConnectionScope[]
}

/** A connection offered where an address is typed. */
export interface ConnectionChoice {
  name: string
  description: string
  /** The address, as written. */
  url: string
  /** The collection it belongs to; '' for the workspace's. */
  where: string
}
