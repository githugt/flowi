import { describe, expect, it } from 'vitest'
import { activityChip, activityItems, finishedSince, flowProgress, hostOf, rowNote, keepFinished, KEEP_FINISHED, messageNote, protocolName, serviceItems, stampSince, unreadTotal, type ActivityItem, type FinishedItem } from './activity'
import { noServices } from '$lib/app/services'
import { tabLive } from '$lib/app/tablive'

const tabs = [
  { node: 'orders', label: 'orders' },
  { node: 'events', label: 'events' },
  { node: 'nightly', label: 'nightly' },
  { node: 'slow', label: 'slow' },
  { node: 'idle', label: 'idle' },
]
const lives = {
  events: { state: 'open', target: 'wss://example.test/stream' },
  orders: { state: 'connecting', target: '' },
}
const flows = { nightly: { run: { running: true } }, idle: { run: { running: false } } } as never
const requests = { events: { sending: false, type: 'async:ws' }, slow: { sending: true, type: 'http' }, orders: { sending: false, type: 'async:mqtt' } }

describe('activityItems', () => {
  it('Given nothing going on When listed Then the list is empty', () => {
    const items = activityItems(tabs, {}, {}, {})

    expect(items).toEqual([])
  })

  it('Given an open connection, a running flow and a send in flight When listed Then each is a row in tab order', () => {
    const items = activityItems(tabs, lives, flows, requests)

    expect(items.map((i) => [i.kind, i.node, i.state, i.stop])).toEqual([
      ['connection', 'events', 'Connected', 'disconnect'],
      ['flow', 'nightly', 'Running', 'cancel-flow'],
      ['send', 'slow', 'Sending', 'cancel-send'],
    ])
    expect(items[0].detail).toBe('WebSocket · wss://example.test/stream')
  })

  it('Given a connection still being made When listed Then it is not there, as the tab shows no dot for it', () => {
    // Before: a connecting or ended connection had no row to be mistaken for live.
    const items = activityItems([{ node: 'orders', label: 'orders' }], lives, {}, requests)

    expect(items).toEqual([])
  })

  it('Given the same tabs When listed Then a row is there exactly when the tab shows its live dot', () => {
    const items = activityItems(tabs, lives, flows, { ...requests, slow: { sending: false, type: 'http' } })

    const dotted = tabs.filter((t) => tabLive(t.node, lives, flows) !== '').map((t) => t.node)
    expect(items.map((i) => i.node)).toEqual(dotted)
  })

  it('Given a tab that is not open When its connection was left open in the store Then it is not listed', () => {
    const items = activityItems([{ node: 'idle', label: 'idle' }], lives, flows, requests)

    expect(items).toEqual([])
  })

  it('Given a send in a tab whose connection is open When listed Then the tab has one row, the connection', () => {
    const items = activityItems([{ node: 'events', label: 'events' }], lives, {}, { events: { sending: true, type: 'async:ws' } })

    expect(items.map((i) => i.kind)).toEqual(['connection'])
  })

  it('Given a name function When listed Then rows carry the tab names it gives', () => {
    const items = activityItems([{ node: 'nightly', label: 'old' }], {}, flows, {}, (t) => `${t.label}!`)

    expect(items[0].name).toBe('old!')
  })
})

describe('protocolName', () => {
  it('Given a request type When named Then the protocol is in words', () => {
    expect(protocolName('async:ws')).toBe('WebSocket')
    expect(protocolName('async:sse')).toBe('SSE')
    expect(protocolName('async:mqtt')).toBe('MQTT')
    expect(protocolName('async:amqp')).toBe('AMQP')
    expect(protocolName(undefined)).toBe('')
  })
})

describe('stampSince', () => {
  it('Given a new item When stamped Then it is dated now, and keeps that date', () => {
    const seen = new Map<string, number>()
    const items = activityItems(tabs, lives, flows, requests)

    const first = stampSince(items, seen, 1000)
    const later = stampSince(items, seen, 5000)

    expect(first.every((i) => i.since === 1000)).toBe(true)
    expect(later.every((i) => i.since === 1000)).toBe(true)
  })

  it('Given an item that stopped and came back When stamped Then it starts again', () => {
    const seen = new Map<string, number>()
    const items = activityItems(tabs, lives, flows, requests)
    stampSince(items, seen, 1000)

    stampSince([], seen, 2000)
    const again = stampSince(items, seen, 3000)

    expect(again[0].since).toBe(3000)
  })
})

describe('activityChip', () => {
  it('Given nothing going on Then the chip stays, calm, and says nothing is running', () => {
    // Before: there was no chip at all with nothing running, so the Activity hub could not be found, let alone opened.
    const chip = activityChip([])

    // Before: the chip's words were just "Activity" with nothing going on, and "3 live" for anything that was.
    expect(chip.text).toBe('Idle')
    expect(chip.idle).toBe(true)
    expect(chip.title).toContain('Nothing is running')
  })

  it('Given things going on Then it counts them and the title says what they are', () => {
    const chip = activityChip(activityItems(tabs, lives, flows, requests))

    expect(chip.idle).toBe(false)
    // Before: a flow, a send and a connection were all "live"; the mockup tells what works (running) from what is held open (live).
    expect(chip.text).toBe('2 running · 1 live')
    expect(chip.title).toBe('Going on in the open tabs: 1 flow running, 1 send in flight, 1 connection open. Click to see them.')
  })
})

describe('streams, the pause list and unread counts', () => {
  // Before: a gRPC stream or an event stream was listed as "a connection" with no word for what it was, and a list that
  // kept moving could not be held still from the footer.
  const t = [{ node: 'grpc', label: 'watch' }, { node: 'sse', label: 'inventory' }, { node: 'ws', label: 'events' }]
  const open = { state: 'open', target: 'https://h' }

  it('lists a gRPC call and an event stream as streams and a socket as a connection', () => {
    const items = activityItems(t, { grpc: { ...open, target: 'grpc://h:50051' }, sse: open, ws: { ...open, target: 'wss://h' } }, {}, { grpc: { sending: false, type: 'grpc' }, sse: { sending: false, type: 'async:sse' }, ws: { sending: false, type: 'async:ws' } })

    expect(items.map((i) => [i.kind, i.state, i.detail])).toEqual([
      ['stream', 'Streaming', 'gRPC · grpc://h:50051'],
      ['stream', 'Streaming', 'SSE · https://h'],
      ['connection', 'Connected', 'WebSocket · wss://h'],
    ])
    expect(items.every((i) => i.pausable && i.stop === 'disconnect')).toBe(true)
  })

  it('carries what Go says of the list: held still, how many wait, how many are new', () => {
    const items = activityItems([t[2]], { ws: { ...open, paused: true, waiting: 4, unread: 0 } }, {}, { ws: { sending: false, type: 'async:ws' } })

    expect([items[0].paused, items[0].waiting, messageNote(items[0])]).toEqual([true, 4, 'Paused, 4 waiting'])
  })

  it('says how many messages are new, and says nothing for a flow or a send', () => {
    expect(messageNote({ pausable: true, paused: false, waiting: 0, unread: 12 })).toBe('12 new')
    expect(messageNote({ pausable: true, paused: false, waiting: 0, unread: 0 })).toBe('')
    expect(messageNote({ pausable: true, paused: true, waiting: 0, unread: 0 })).toBe('Paused')
    expect(messageNote({ unread: 5 })).toBe('')
  })

  it('puts the new messages in the chip, and the streams in its title', () => {
    const rows = [{ kind: 'stream' as const, unread: 2 }, { kind: 'connection' as const, unread: 1 }, { kind: 'flow' as const }]

    expect(unreadTotal(rows)).toBe(3)
    expect(activityChip(rows)?.text).toBe('1 running · 2 live · 3 new')
    expect(activityChip(rows)?.title).toContain('1 stream open')
    expect(activityChip(rows)?.title).toContain('3 new messages')
    expect(activityChip([{ kind: 'flow' }])?.text).toBe('1 running')
  })
})

describe('services', () => {
  it('Given the replayer and the schedules running When listed Then each is a row that opens its screen and stops by its own call', () => {
    const items = serviceItems({ ...noServices, replayer: { state: 'running', addr: '127.0.0.1:8080' }, schedules: { state: 'running', triggerAddr: '', upcoming: 3 } })

    expect(items.map((i) => [i.id, i.kind, i.node, i.stop])).toEqual([
      ['service:replayer', 'service', 'screen:replayer', 'stop-replayer'],
      ['service:schedules', 'service', 'screen:schedules', 'stop-schedules'],
    ])
    expect(items[0].detail).toBe('Answering calls on 127.0.0.1:8080')
    expect(items[1].detail).toBe('Firing schedules while this window is open · 3 due')
  })

  it('Given a recording When listed Then it is a row that opens the Record tool and stops by its own call', () => {
    const items = serviceItems({ ...noServices, recorder: { state: 'recording', addr: '127.0.0.1:8787', upstream: '', paused: false, counts: { ...noServices.recorder.counts, calls: 1 } } })

    expect(items.map((i) => [i.id, i.node, i.state, i.stop, i.detail])).toEqual([['service:recorder', 'screen:record', 'Recording', 'stop-recorder', '1 call caught on 127.0.0.1:8787']])
  })

  it('Given the services stopped or still starting When listed Then there is no row', () => {
    const starting = { ...noServices, replayer: { state: 'starting', addr: '' }, schedules: { state: 'stopping', triggerAddr: '', upcoming: 0 } }

    expect(serviceItems(noServices)).toEqual([])
    expect(serviceItems(starting)).toEqual([])
  })

  it('Given a service row When the chip counts Then it is one of the live ones and the title names it', () => {
    const chip = activityChip([{ kind: 'service' }, { kind: 'flow' }])

    expect(chip.text).toBe('1 running · 1 live')
    expect(chip.title).toContain('1 service running')
  })
})

describe('what finished', () => {
  const row = (id: string, since: number): ActivityItem => ({ id, kind: 'flow', node: id.split(':')[1], name: id, state: 'Running', detail: 'Flow', stop: 'cancel-flow', since })

  it('Given a row that is gone When looked at again Then it is finished, with how long it went on', () => {
    // Before: a run that ended left no trace, so there was nowhere to go back to what had just finished.
    const before = [row('flow:a', 1000), row('flow:b', 2000)]

    const gone = finishedSince(before, [{ id: 'flow:b' }], 6000, (i) => `note of ${i.name}`)

    expect(gone).toEqual([{ id: 'flow:a', kind: 'flow', node: 'a', name: 'flow:a', detail: 'Flow', endedAt: 6000, took: 5000, note: 'note of flow:a', ok: null }])
  })

  it('Given nothing gone When looked at again Then nothing finished', () => {
    const before = [row('flow:a', 1000)]

    expect(finishedSince(before, [{ id: 'flow:a' }], 9000)).toEqual([])
    expect(finishedSince([], [], 9000)).toEqual([])
  })

  it('Given a flow that finished twice When kept Then it is listed once, newest first, and the list is cut', () => {
    const f = (id: string, endedAt: number): FinishedItem => ({ id, kind: 'flow', node: id, name: id, detail: '', endedAt, took: 0, note: '', ok: null })
    let list = keepFinished([], [f('a', 1), f('b', 2)])
    list = keepFinished(list, [f('a', 3)])

    expect(list.map((i) => [i.id, i.endedAt])).toEqual([['a', 3], ['b', 2]])
    const many = keepFinished([], Array.from({ length: KEEP_FINISHED + 4 }, (_, i) => f(`r${i}`, i)))
    expect(many).toHaveLength(KEEP_FINISHED)
    expect(many[0].id).toBe(`r${KEEP_FINISHED + 3}`)
  })
})

describe('the words of an Activity row', () => {
  // Before: a row said "WebSocket · wss://shop.staging.example.com/events" and nothing about how far a flow had got.
  it('Given a target When its host is read Then the scheme, the path and an example domain are gone', () => {
    expect(hostOf('wss://shop.staging.example.com/events?x=1')).toBe('shop.staging')
    expect(hostOf('https://api.example.test/v1')).toBe('api')
    expect(hostOf('localhost:8080/path')).toBe('localhost:8080')
    expect(hostOf(undefined)).toBe('')
    expect(hostOf('  ')).toBe('')
  })

  it('Given the steps of a run When progress is read Then only the finished ones are counted', () => {
    expect(flowProgress({ a: 'passed', b: 'running', c: 'pending' })).toBe('1 step done')
    expect(flowProgress({ a: 'passed', b: 'failed', c: 'waiting' })).toBe('2 steps done')
    expect(flowProgress({ a: 'running' })).toBe('')
    expect(flowProgress(undefined)).toBe('')
  })

  it('Given each kind of row When its note is read Then the time is the stronger part', () => {
    const base = { id: 'x', node: 'x', name: 'x', state: '', detail: 'Answering calls', stop: 'cancel-flow' as const, since: 0 }

    expect(rowNote({ ...base, kind: 'flow', progress: '2 steps done' }, '4 s')).toEqual([{ t: '2 steps done · running for ' }, { t: '4 s', b: true }])
    expect(rowNote({ ...base, kind: 'flow' }, '4 s')).toEqual([{ t: 'running for ' }, { t: '4 s', b: true }])
    expect(rowNote({ ...base, kind: 'send' }, '1 s')).toEqual([{ t: 'waiting for the response · ' }, { t: '1 s', b: true }])
    expect(rowNote({ ...base, kind: 'service' }, '1 s')).toEqual([{ t: 'Answering calls' }])
    expect(rowNote({ ...base, kind: 'connection', host: 'shop' }, '9 s')).toEqual([{ t: 'shop', b: true }, { t: ' · ' }, { t: 'open for ' }, { t: '9 s', b: true }])
  })
})

describe('what the Activity card counts', () => {
  it('Given a row that went away When its outcome is asked for Then finishedSince records it', () => {
    const before: ActivityItem[] = [{ id: 'flow:a', kind: 'flow', node: 'a', name: 'a', state: 'Running', detail: '', stop: 'cancel-flow', since: 1000 }]

    const gone = finishedSince(before, [], 9000, () => '', () => false)

    expect(gone[0].ok).toBe(false)
    expect(finishedSince(before, [], 9000)[0].ok).toBeNull()
  })
})
