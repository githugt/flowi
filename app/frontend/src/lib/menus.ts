// The tree's context menu: the entries come from Go; this runs them, asking first where they say to.
import { BlueprintsService, FlowService, ManagerService, SystemService, WorkspaceService } from '../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { app } from './app.svelte'
import { ui, type MenuItem } from './ui.svelte'
import type { MenuEntry } from './types'
import { addToFlowTargets, requestOfRow } from './addtoflow'
import { errorText } from './errors'
import { plural } from './plural'
import { collectionOfRow, pageNode } from './collectionpage'
import { rowExtras } from './rowextras'
import { dependentsOf, tabsIn, unmountNote } from './unmount'
import { collectionRoot } from './treewalk'
import { copy } from './clip'
import { changesNode } from './changes'
import { runnableRow } from './runner'

const needsTabsClosed = ['rename', 'delete', 'discardDraft']

// `as` is the row whose menu it is when that is not the row itself: a collection in the Flows section asks for the
// menu of its Flows group, so its New folder makes a folder among the flows.
export async function rowMenu(id: string, as = id): Promise<MenuItem[]> {
  const ids = app.marked.includes(id) ? [...app.marked] : [as]
  if (!app.marked.includes(id)) app.marked = []
  const entries = (await WorkspaceService.Menu(ids)) as unknown as MenuEntry[]
  const items: MenuItem[] = entries.map((e) => ({ label: e.label, run: () => run(e, ids) }))
  // A collection's row also opens its page: what it is about, how it stands, what it uses and how it is set up.
  const collection = ids.length === 1 ? collectionOfRow(app.find(id)) : ''
  if (collection) {
    const name = app.find(id)?.label ?? 'Collection'
    // The review and the chain builder are reachable from here whether or not anything differs or a value is missing.
    items.unshift(
      { label: 'Collection overview', run: () => app.openScreen(pageNode(collection), name) },
      { label: 'Review changes…', run: () => app.openScreen(changesNode(collection), `Changes · ${name}`) },
      { label: 'Build a flow that reaches a request…', run: () => (ui.chain = { collection, request: '', label: '' }) },
    )
  }
  // Wherever a flow can be made, it can also be made from a blueprint, there.
  const at = items.findIndex((_, i) => entries[i].action === 'newFlow')
  if (at >= 0 && ids.length === 1) {
    const where = (await BlueprintsService.Where(ids[0])) as unknown as { collection: string; folder: string }
    items.splice(at + 1, 0, { label: 'New flow from blueprint…', run: () => (ui.blueprint = where) })
  }
  // A request can go into an open flow of its collection as a step.
  const req = ids.length === 1 ? requestOfRow(ids[0]) : null
  if (req) {
    const at = items.findIndex((_, i) => entries[i].action === 'rename')
    const adds = addToFlowTargets(ids[0], app.tabs).map((t) => ({ label: `Add to flow “${t.label}”`, run: () => addToFlow(t.node, req.id) }))
    // And any request can be the goal of a flow that sends what it needs first (the chain builder).
    const build = { label: 'Build a flow that reaches this request…', run: () => buildChain(req, app.find(ids[0])?.label ?? 'this request') }
    items.splice(at >= 0 ? at : items.length, 0, ...adds, build)
  }
  items.push(...extraItems(ids))
  // A collection, a folder of requests, a request or a flow can be run: from its row, with the way to run it chosen first.
  const row = ids.length === 1 ? app.find(ids[0]) : undefined
  if (runnableRow(row)) items.unshift(...runItems(ids[0]))
  return items
}

/** Run… opens the Run window; Run as… picks where it goes first (here, on a schedule, on a command line). */
function runItems(row: string): MenuItem[] {
  const open = (mode: string) => () => void app.openRunner(row, mode)
  const as = (x: number, y: number) =>
    ui.openMenu(x, y, [
      { label: 'Here, now', run: open('here') },
      { label: 'On a schedule', run: open('schedule') },
      { label: 'Command line', run: open('cli') },
    ])
  return [
    { label: 'Run…', run: open('here') },
    { label: 'Run as…', run: () => as(ui.menuAt.x, ui.menuAt.y) },
    { separator: true, label: '', run: () => {} },
  ]
}

/** Entries the window adds to a row's menu itself: use an environment, relocate or unmount a missing collection, find the row on disk. */
function extraItems(ids: string[]): MenuItem[] {
  const id = ids[0]
  const row = app.find(id)
  const extras = rowExtras(row, app.tree?.selected ?? '', ids.length > 1)
  const out: MenuItem[] = []
  const rule = { separator: true, label: '', run: () => {} }
  for (const kind of extras) {
    if (kind === 'move-to') out.push({ label: 'Move to…', run: () => (ui.moving = [id]) })
    else if (kind === 'rename-collection') out.push({ label: 'Rename collection…', run: () => renameCollection(id, row?.label ?? '') })
    else if (kind === 'use-environment') out.unshift({ label: 'Use this environment', run: () => void app.selectEnvironment(row?.label ?? '') })
    else if (kind === 'relocate') out.push({ label: 'Relocate…', run: () => void relocateMissing(id.replace(/^m:/, ''), row?.label.replace(/ \(missing\)$/, '') ?? '') })
    else if (kind === 'unmount') out.push({ label: 'Unmount…', run: () => void unmountMissing(id.replace(/^m:/, ''), row?.label.replace(/ \(missing\)$/, '') ?? '') })
    else if (kind === 'show-in-folder') out.push({ label: 'Show in folder', run: () => void WorkspaceService.RevealNode(id).catch(ui.fail) })
    else if (kind === 'copy-path') out.push({ label: 'Copy path', run: () => void WorkspaceService.PathOf(id).then((p) => copy(p, 'the path')) })
  }
  const at = out.findIndex((i) => i.label === 'Show in folder')
  if (at > 0) out.splice(at, 0, rule)
  return out
}

function renameCollection(rowId: string, label: string) {
  const id = rowId.replace(/^c:/, '')
  const go = async (name: string, drop = false): Promise<void> => {
    if (await ManagerService.RenameCollection(id, name, drop)) {
      ui.confirm('Comments will be lost', 'The collection file has comments; saving rewrites it without them. Save anyway?', () => void go(name, true), 'Save')
    }
  }
  ui.prompt({ title: 'Rename collection', label: 'Name', initial: label, done: (name) => go(name).catch(ui.fail) })
}

// Relocate… asks for the folder the collection moved to and points it there. Before: it only opened the Collections screen.
async function relocateMissing(collection: string, name: string) {
  try {
    const dir = await SystemService.PickFolder(`Where did ${name || collection} go?`)
    if (!dir) return
    await ManagerService.Relocate(collection, dir)
    ui.toast(`${name || collection} is now at ${dir}`)
  } catch (e) {
    ui.toast(errorText(e), 'error')
  }
}

async function unmountMissing(collection: string, name: string) {
  const view = (await ManagerService.State()) as unknown as { collections: { name: string; deps: { name: string }[] }[] }
  const open = tabsIn(collectionRoot(app.tree?.roots, collection), app.tabs)
  ui.confirm(`Unmount ${name || collection}?`, unmountNote(name || collection, open, dependentsOf(name, view.collections)), () => ManagerService.Unmount(collection), 'Unmount')
}

/**
 * The Delete entry of a row's tree menu, for a place that is not the tree (a tab's menu): it asks the same question, with
 * the warning about what runs it, and closes the tabs the same way. null when the row cannot be deleted.
 *
 * Before: the request editor had its own "Delete this request…" that asked a bare "Delete X?" and skipped the warning.
 */
export async function rowDeleter(id: string): Promise<{ label: string; run: () => void } | null> {
  const entries = (await WorkspaceService.Menu([id])) as unknown as MenuEntry[]
  const e = entries.find((x) => x.action === 'delete')
  return e ? { label: e.label, run: () => void run(e, [id]) } : null
}

/** Opens the "Build a flow that reaches this request" dialog for a request (its collection and id) with the name the title shows. */
export function buildChain(req: { collection: string; id: string }, label: string) {
  ui.chain = { collection: req.collection, request: req.id, label }
}

async function addToFlow(flow: string, request: string) {
  try {
    await FlowService.AddRequestStep(flow, request)
    app.active = flow
  } catch (e) {
    ui.toast(errorText(e), 'error')
  }
}

async function run(e: MenuEntry, ids: string[]) {
  // A rename or delete closes the tabs of its rows, so it says first when that loses unsaved edits.
  const unsaved = e.guard === 'dirty' ? (await tabsAffected(ids)).filter((id) => app.isDirty(id)).length : 0
  const lost = unsaved ? `Unsaved edits in ${plural(unsaved, 'open tab')} will be lost.` : ''
  const go = async (text = '', protocol = '') => {
    if (needsTabsClosed.includes(e.action)) await app.closeAll(await tabsAffected(ids))
    await WorkspaceService.Do(e.action, ids, text, protocol)
  }
  const ask = () => {
    if (e.dialog === 'move') {
      ui.moving = ids
    } else if (e.dialog === 'labels') {
      ui.labelling = ids[0]
    } else if (e.prompt) {
      ui.prompt({
        title: e.prompt.title,
        label: e.prompt.label,
        initial: e.prompt.initial,
        protocols: e.prompt.protocols?.map((p) => ({ id: p.id, label: p.label })),
        protocolsLabel: e.action === 'newDataset' ? 'Database' : e.action === 'newDataFile' ? 'File type' : undefined,
        done: (text, protocol) => go(text, protocol),
      })
    } else if (e.confirm) {
      ui.confirm(e.confirmTitle || 'Delete', `${e.confirm} ${lost}`.trim(), () => go(), e.confirmAction || 'Delete')
    } else {
      void go()
    }
  }
  // A delete's own question carries the warning; anything else is asked about it first.
  if (lost && !e.confirm) ui.confirm('Unsaved edits', `${lost} Continue?`, ask, 'Continue')
  else ask()
}

export async function tabsAffected(ids: string[]): Promise<string[]> {
  const out = new Set(ids)
  for (const id of ids) for (const inner of (await WorkspaceService.Inside(id)) as string[]) out.add(inner)
  return [...out]
}

// The "New" menu: quick starts and creation in a chosen collection or folder.
// Before: one flat list of 17 items, six of them the same six kinds again "in a collection…". Now the first list
// has the quick starts and one "New in a collection…" that opens the second, so the menu is eleven items and two rules.
export function newMenu(at?: { x: number; y: number }): MenuItem[] {
  return [
    { label: 'New request', run: () => WorkspaceService.NewScratchRequest() },
    { label: 'New flow', run: () => WorkspaceService.NewScratchFlow() },
    { label: 'New message request', run: newScratchMessage },
    { label: 'New GraphQL request', run: () => newScratchNamed('graphql', 'New GraphQL request') },
    { label: 'New gRPC request', run: () => newScratchNamed('grpc', 'New gRPC request') },
    { label: 'New database query', run: newScratchDataset },
    { label: 'New data file query', run: newScratchFileQuery },
    { separator: true, label: '', run: () => {} },
    { label: 'New in a collection…', run: () => ui.openMenu(at?.x ?? 80, at?.y ?? 80, newInCollectionMenu()) },
    { label: 'New flow from blueprint…', run: () => (ui.blueprint = { collection: '', folder: '' }) },
    { separator: true, label: '', run: () => {} },
    { label: 'New environment…', run: promptNewEnvironment },
    { label: 'New collection…', run: () => (ui.newCollection = true) },
  ]
}

/** The second list: the same kinds made in a collection or folder you choose. */
export function newInCollectionMenu(): MenuItem[] {
  const ask = (kind: string, title: string, tree: 'requests' | 'flows', label: string, withProtocol = false, choices = protocols, choiceLabel?: string) => () => {
    ui.place = {
      title,
      action: 'Create',
      tree,
      name: { label, initial: '' },
      protocols: withProtocol ? choices : undefined,
      protocolsLabel: choiceLabel,
      note: 'Leave the name empty for the next "untitled".',
      done: (row, name, protocol) => WorkspaceService.NewAt(kind, row, name, protocol),
    }
  }
  return [
    { label: 'Request…', run: ask('request', 'New request', 'requests', 'Name or path (for example users/create)') },
    { label: 'Message request…', run: ask('async', 'New message request', 'requests', 'Name or path (for example orders/placed)', true) },
    { label: 'GraphQL request…', run: ask('graphql', 'New GraphQL request', 'requests', 'Name or path (for example users/get-user)') },
    { label: 'gRPC request…', run: ask('grpc', 'New gRPC request', 'requests', 'Name or path (for example shop/get-order)') },
    { label: 'Database query…', run: ask('dataset', 'New database query', 'requests', 'Name or path (for example customers/by-id)', true, databases, 'Database') },
    { label: 'Data file query…', run: ask('dataset', 'New data file query', 'requests', 'Name or path (for example reports/sales)', true, dataFiles, 'File type') },
    { label: 'Flow…', run: ask('flow', 'New flow', 'flows', 'Name or path (for example journeys/signup)') },
  ]
}

const protocols = [
  ['ws', 'WebSocket'], ['sse', 'Server-Sent Event'], ['mqtt', 'MQTT'], ['kafka', 'Kafka'], ['amqp', 'AMQP (RabbitMQ)'], ['amqp10', 'AMQP 1.0 (Artemis, Qpid…)'], ['nats', 'NATS'],
  ['redis', 'Redis'], ['sqs', 'AWS SQS'], ['sns', 'AWS SNS'], ['servicebus', 'Azure Service Bus'], ['pubsub', 'Google Pub/Sub'],
].map(([id, label]) => ({ id, label }))

const databases = [
  ['postgres', 'PostgreSQL'], ['mysql', 'MySQL'], ['mariadb', 'MariaDB'], ['sqlite', 'SQLite'],
].map(([id, label]) => ({ id, label }))

// Data files are their own kind of source: no server, no login, just a file or a folder of them.
const dataFiles = [['csv', 'CSV files'], ['xlsx', 'Excel files'], ['parquet', 'Parquet files']].map(([id, label]) => ({ id, label }))

// A GraphQL or gRPC request asks for its name first, like the same entry of the right-click menu; blank is the next
// "untitled". The draft goes to Scratch like New request.
function newScratchNamed(kind: string, title: string) {
  ui.prompt({
    title,
    label: 'Name (blank for untitled)',
    initial: '',
    done: (path) => WorkspaceService.NewAt(kind, '', path, ''),
  })
}

// A dataset query needs its database before it can be made; the draft goes to Scratch like New request.
function newScratchDataset() {
  ui.prompt({
    title: 'New database query',
    label: 'Name (blank for untitled)',
    initial: '',
    protocols: databases,
    protocolsLabel: 'Database',
    done: (path, driver) => WorkspaceService.NewAt('dataset', '', path, driver),
  })
}

function newScratchFileQuery() {
  ui.prompt({
    title: 'New data file query',
    label: 'Name (blank for untitled)',
    initial: '',
    protocols: dataFiles,
    protocolsLabel: 'File type',
    done: (path, driver) => WorkspaceService.NewAt('dataset', '', path, driver),
  })
}

// A message request needs its protocol before it can be made; the draft goes to Scratch like New request.
function newScratchMessage() {
  ui.prompt({
    title: 'New message request',
    label: 'Name (blank for untitled)',
    initial: '',
    protocols,
    done: (path, protocol) => WorkspaceService.NewAt('async', '', path, protocol),
  })
}

/** Asks for a name and creates an environment in the workspace; its tab opens. */
export function promptNewEnvironment() {
  ui.prompt({
    title: 'New environment',
    label: 'Name',
    initial: '',
    done: (name) => WorkspaceService.Do('newEnvironment', ['environments'], name, ''),
  })
}
