// What is going on right now across the open tabs, as a list: the footer's "2 live" chip and the panel under it.
// "Live" is not defined again here: a connection that is open and a flow that is running are whatever `tabLive` (the
// green dot on a tab) says they are. A send in flight is added to the list because a slow one in another tab can be
// waited on for a long time with nothing showing it, and each row can be stopped.
// Before: the footer said "Running 1 flow · 2 sends" in words that named nothing and could not be clicked, and an open
// connection in a tab behind the one in front was not shown anywhere.
import { tabLive } from '$lib/app/tablive'
import { plural } from '$lib/format/plural'
import type { ServiceState } from '$lib/app/services'
import type { FlowView, LiveView, RequestView } from '$lib/app/types'

export type ActivityKind = 'connection' | 'stream' | 'flow' | 'send' | 'service'

/**
 * How a row is stopped: the same calls as the buttons in its own tab (Disconnect, the flow's Cancel, the send's Cancel),
 * and the Stop of the replayer's and the schedules' own screens.
 */
export type ActivityStop = 'disconnect' | 'cancel-flow' | 'cancel-send' | 'stop-replayer' | 'stop-recorder' | 'stop-schedules'

export interface ActivityItem {
  /** Unique across kinds: one row per tab. */
  id: string
  kind: ActivityKind
  /** The tab it lives in, to jump to (for a service, its screen: opened when it is not a tab yet). */
  node: string
  name: string
  /** One word for the state: Connected, Running, Sending. */
  state: string
  /** What it is: "WebSocket · wss://host/stream", "Flow", "Request". */
  detail: string
  stop: ActivityStop
  /** A kept-open list of messages (connection or stream): it can be paused, and has messages not yet seen. */
  pausable?: boolean
  /** The list is held still; `waiting` messages came meanwhile and show on resume. */
  paused?: boolean
  waiting?: number
  /** Received messages not seen yet: cleared while the tab is in front. */
  unread?: number
  /** When the window first saw it going, in ms since the epoch: set by `stampSince`. */
  since?: number
  /** The coloured word before the name, as in the sidebar: the method of a request, WS, SSE, FLOW. Empty for a service. */
  verb?: string
  /** Where a connection is, without the scheme and the path: "shop.staging". */
  host?: string
  /** How far a flow has got, in words: "3 steps done". */
  progress?: string
}

type TabRef = { node: string; label: string }

const PROTOCOLS: Record<string, string> = { ws: 'WebSocket', sse: 'SSE', mqtt: 'MQTT', nats: 'NATS', grpc: 'gRPC' }

/** What the request types that push a stream of messages to the window are: they are listed as streams, not connections. */
const STREAMS = new Set(['sse', 'grpc'])

/** "WebSocket" for the request type "async:ws"; the type in capitals for one this list does not know. */
export function protocolName(type: string | undefined): string {
  const id = (type ?? '').split(':').pop() ?? ''
  return PROTOCOLS[id] ?? id.toUpperCase()
}

/** "shop.staging" for "wss://shop.staging.example.com/events": the host, minus the scheme, the path and a trailing example domain. */
export function hostOf(target: string | undefined): string {
  const t = (target ?? '').trim()
  if (!t) return ''
  const host = t.replace(/^[a-z][a-z0-9+.-]*:\/\//i, '').split(/[/?#\s]/)[0]
  return host.replace(/\.example\.(com|org|net|test)$/i, '')
}

/** "3 steps done" for the steps of a run that have finished; empty before the first one has. */
export function flowProgress(statuses: Record<string, string | undefined> | undefined): string {
  const done = Object.values(statuses ?? {}).filter((s) => s && s !== 'running' && s !== 'pending' && s !== 'waiting').length
  return done ? plural(done, 'step') + ' done' : ''
}

/**
 * The items that are going on in the open tabs, in tab order, one per tab. A tab with a connection open or a flow running
 * is there by `tabLive`; a tab whose request is waiting for its response is there as a send. `nameOf` gives a tab's name.
 */
export function activityItems(
  tabs: TabRef[],
  lives: Record<string, Pick<LiveView, 'state' | 'target' | 'paused' | 'waiting' | 'unread'> | undefined>,
  flows: Record<string, Pick<FlowView, 'run'> | undefined>,
  requests: Record<string, Pick<RequestView, 'sending' | 'type'> | undefined>,
  nameOf: (tab: TabRef) => string = (t) => t.label,
  verbOf: (tab: TabRef) => string | undefined = () => undefined,
): ActivityItem[] {
  const out: ActivityItem[] = []
  for (const t of tabs) {
    const name = nameOf(t)
    const live = tabLive(t.node, lives, flows)
    if (live === 'running') {
      out.push({ id: `flow:${t.node}`, kind: 'flow', node: t.node, name, state: 'Running', detail: 'Flow', stop: 'cancel-flow', verb: 'FLOW', progress: flowProgress(flows[t.node]?.run?.statuses) })
    } else if (live === 'live') {
      const l = lives[t.node]
      const type = requests[t.node]?.type
      const how = protocolName(type)
      const stream = STREAMS.has((type ?? '').split(':').pop() ?? '')
      out.push({
        id: `${stream ? 'stream' : 'connection'}:${t.node}`,
        kind: stream ? 'stream' : 'connection',
        node: t.node,
        name,
        state: stream ? 'Streaming' : 'Connected',
        detail: [how, l?.target].filter(Boolean).join(' · ') || (stream ? 'Stream' : 'Connection'),
        verb: verbOf(t) || (type ?? '').split(':').pop()?.toUpperCase() || '',
        host: hostOf(l?.target),
        stop: 'disconnect',
        pausable: true,
        paused: !!l?.paused,
        waiting: l?.waiting ?? 0,
        unread: l?.unread ?? 0,
      })
    } else if (requests[t.node]?.sending) {
      out.push({ id: `send:${t.node}`, kind: 'send', node: t.node, name, state: 'Sending', detail: 'Request', stop: 'cancel-send', verb: verbOf(t) ?? '' })
    }
  }
  return out
}

/**
 * Gives each item the time it was first seen, and forgets what is no longer listed, so a connection that closes and opens
 * again starts at zero. `seen` is kept by the caller between calls. Neither Go nor the views say when a run or a
 * connection began, so "for 12 s" is counted from when this window saw it.
 */
export function stampSince(items: ActivityItem[], seen: Map<string, number>, now: number): ActivityItem[] {
  const ids = new Set(items.map((i) => i.id))
  for (const id of [...seen.keys()]) if (!ids.has(id)) seen.delete(id)
  return items.map((i) => {
    if (!seen.has(i.id)) seen.set(i.id, now)
    return { ...i, since: seen.get(i.id) }
  })
}

/** The replayer and the schedule runner while they work: they go on after their screen is closed, so the hub lists them. */
export function serviceItems(s: ServiceState): ActivityItem[] {
  const out: ActivityItem[] = []
  if (s.replayer.state === 'running') {
    out.push({ id: 'service:replayer', kind: 'service', node: 'screen:replayer', name: 'Replayer', state: 'Running', detail: s.replayer.addr ? `Answering calls on ${s.replayer.addr}` : 'Answering calls', stop: 'stop-replayer' })
  }
  if (s.recorder.state === 'recording') {
    const n = s.recorder.counts.calls
    out.push({ id: 'service:recorder', kind: 'service', node: 'screen:record', name: 'Recorder', state: s.recorder.paused ? 'Paused' : 'Recording', detail: `${n} call${n === 1 ? '' : 's'} caught${s.recorder.addr ? ` on ${s.recorder.addr}` : ''}`, stop: 'stop-recorder' })
  }
  if (s.schedules.state === 'running') {
    const due = s.schedules.upcoming
    out.push({ id: 'service:schedules', kind: 'service', node: 'screen:schedules', name: 'Schedules', state: 'Running', detail: `Firing schedules while this window is open${due ? ` · ${due} due` : ''}`, stop: 'stop-schedules' })
  }
  return out
}

/** A row that went away: what ended, when, and how long it had gone on. Kept for the "Finished" part of the hub. */
export interface FinishedItem {
  id: string
  kind: ActivityKind
  node: string
  name: string
  detail: string
  /** The coloured word it had (see `ActivityItem.verb`). */
  verb?: string
  /** When the window saw it end, in ms since the epoch. */
  endedAt: number
  /** How long it had been going, in ms. */
  took: number
  /** How it came out, when the tab says ("3 of 4 steps passed"); empty when nothing is known. */
  note: string
  /** Whether it passed: null when nothing says (a connection that closed, a service that stopped). */
  ok: boolean | null
}

/** How many finished rows the hub keeps: the list shows the latest few, and the Activity card's strip draws them all. */
export const KEEP_FINISHED = 24

/**
 * The rows of `before` that are not in `now`: they ended since the last look. `noteOf` words how one came out.
 * Before: a run that ended left no trace, so there was nowhere to go back to what had just finished.
 */
export function finishedSince(before: ActivityItem[], now: Pick<ActivityItem, 'id'>[], at: number, noteOf: (i: ActivityItem) => string = () => '', okOf: (i: ActivityItem) => boolean | null = () => null): FinishedItem[] {
  const still = new Set(now.map((i) => i.id))
  return before
    .filter((i) => !still.has(i.id))
    .map((i) => ({ id: i.id, kind: i.kind, node: i.node, name: i.name, detail: i.detail, verb: i.verb, endedAt: at, took: Math.max(0, at - (i.since ?? at)), note: noteOf(i), ok: okOf(i) }))
}

/** The newest finished rows first, one per row id (a flow that ran twice shows its latest), cut to `max`. */
export function keepFinished(list: FinishedItem[], added: FinishedItem[], max = KEEP_FINISHED): FinishedItem[] {
  const fresh = new Set(added.map((i) => i.id))
  return [...added.slice().reverse(), ...list.filter((i) => !fresh.has(i.id))].slice(0, max)
}

export interface ActivityChip {
  text: string
  /** Flows running and sends in flight: drawn with a spinner. */
  running: number
  /** Connections, streams and services that are up: drawn with a pulsing dot. */
  live: number
  /** Messages received that nobody has looked at. */
  unread: number
  title: string
  /** Nothing is going on: the chip stays, calm, so the hub is always one click away. */
  idle: boolean
}

/** Messages received that nobody has looked at, over every row. */
export function unreadTotal(items: Pick<ActivityItem, 'unread'>[]): number {
  return items.reduce((n, i) => n + (i.unread ?? 0), 0)
}

/** The footer chip. It is always there: "Idle" with nothing going on, "2 running · 1 live · 4 new" when something is. */
export function activityChip(items: Pick<ActivityItem, 'kind' | 'unread'>[]): ActivityChip {
  if (!items.length) return { text: 'Idle', running: 0, live: 0, unread: 0, title: 'Nothing is running. Click to see what is going on here, and what has just finished.', idle: true }
  const n = (k: ActivityKind) => items.filter((i) => i.kind === k).length
  const unread = unreadTotal(items)
  const parts = [
    n('flow') ? `${plural(n('flow'), 'flow')} running` : '',
    n('send') ? `${plural(n('send'), 'send')} in flight` : '',
    n('connection') ? `${plural(n('connection'), 'connection')} open` : '',
    n('stream') ? `${plural(n('stream'), 'stream')} open` : '',
    n('service') ? `${plural(n('service'), 'service')} running` : '',
    unread ? `${unread} new ${unread === 1 ? 'message' : 'messages'}` : '',
  ].filter(Boolean)
  const running = n('flow') + n('send')
  const live = items.length - running
  const text = [running ? `${running} running` : '', live ? `${live} live${unread ? ` · ${unread} new` : ''}` : unread ? `${unread} new` : ''].filter(Boolean).join(' · ')
  return { text, running, live, unread, title: `Going on in the open tabs: ${parts.join(', ')}. Click to see them.`, idle: false }
}

/** The words of a row's second line: how many messages wait behind a paused list, or how many are new. */
export function messageNote(i: Pick<ActivityItem, 'pausable' | 'paused' | 'waiting' | 'unread'>): string {
  if (!i.pausable) return ''
  if (i.paused) return i.waiting ? `Paused, ${i.waiting} waiting` : 'Paused'
  return i.unread ? `${i.unread} new` : ''
}

/** The words of a running row's second line, as parts so the time can be drawn in the stronger colour: `b` marks it. */
export function rowNote(i: ActivityItem, elapsed: string): { t: string; b?: boolean }[] {
  if (i.kind === 'flow') return [{ t: i.progress ? `${i.progress} · running for ` : 'running for ' }, { t: elapsed, b: true }]
  if (i.kind === 'send') return [{ t: 'waiting for the response · ' }, { t: elapsed, b: true }]
  if (i.kind === 'service') return [{ t: i.detail }]
  const note = messageNote(i)
  return [
    ...(i.host ? [{ t: i.host, b: true }, { t: ' · ' }] : []),
    ...(i.paused ? [{ t: note, b: false }] : [{ t: `open for ` }, { t: elapsed, b: true }]),
  ]
}
