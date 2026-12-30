// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { captures, fileSender, recordingSender } from '$lib/response/capture.svelte'
import type { CaptureMessage, CaptureView, LiveView } from '$lib/app/types'
import LivePanel from './LivePanel.svelte'
import CaptureSendDialog from './CaptureSendDialog.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const node = 'r:C1:R1'
const live: LiveView = { node, state: 'open', error: '', target: 'wss://h/live', canSend: true, prefill: '', dropped: 0, messages: [] }

const message = (id: number, body: string, extra: Partial<CaptureMessage> = {}): CaptureMessage => ({ id, number: id, at: '12:04:18', type: 'text', body, binary: false, include: true, origin: 'recorded', masked: false, ...extra })
const view = (extra: Partial<CaptureView> = {}): CaptureView => ({
  node, phase: 'idle', canRecord: true, max: 0, forSeconds: 0, suggestedFile: 'captures/orders-stream.csv', count: 0, elapsed: 0, percent: 0, stopped: '', stoppedText: '', partial: 0, page: 0, pages: 1,
  file: '', unsaved: false, problem: '', busy: '', ticked: 0, edited: 0, added: 0, masked: 0, hold: 1000, sentDone: 0, sentOf: 0, messages: [], targets: [], report: null, data: null, ...extra,
})
const recorded = (extra: Partial<CaptureView> = {}): CaptureView =>
  view({ phase: 'recorded', canRecord: false, max: 100, count: 2, stopped: 'count', stoppedText: 'stopped at the count', ticked: 2, percent: 100, messages: [message(1, '{"id":1}'), message(2, '{"id":2}')],
    targets: [{ path: 'orders/sink', name: 'Orders sink', protocol: 'ws', note: '', needs: '' }, { path: 'orders/fixed', name: 'Fixed sink', protocol: 'ws', note: 'Its message does not read {{payload}}, so each message would send the same text.', needs: '' }], ...extra })

function open(v: CaptureView = view()) {
  fake.answer('RequestService.CaptureState', () => v)
  return render(LivePanel, { live, node, onback: () => {} })
}
const asked = (name: string) => fake.callsTo(`RequestService.${name}`)

beforeEach(() => {
  fake.reset()
  captures.stop()
})
afterEach(cleanup)

describe('recording a live message feed', () => {
  // Before: the live feed could be read and cleared, but a set of its messages could not be kept.
  it('offers Record… only while the connection is open and nothing is recorded', async () => {
    open(view({ canRecord: false }))

    const record = (await screen.findByRole('button', { name: /Record…/ })) as HTMLButtonElement

    expect(record.disabled).toBe(true)
    fake.emit('capture', view({ canRecord: true }))
    await waitFor(() => expect(record.disabled).toBe(false))
  })

  it('starts a recording with the count, the time and no file unless one is asked for', async () => {
    open()

    await fireEvent.click(await screen.findByRole('button', { name: /Record…/ }))
    await fireEvent.input(screen.getByRole('textbox', { name: 'Messages' }), { target: { value: '50' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Start recording' }))

    await waitFor(() => expect(asked('CaptureStart')).toHaveLength(1))
    expect(asked('CaptureStart')[0]).toEqual([node, 50, 30, ''])
  })

  it('saves the recording as a file when asked, in the suggested place until another is typed', async () => {
    open()

    await fireEvent.click(await screen.findByRole('button', { name: /Record…/ }))
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Save as a file' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Start recording' }))

    await waitFor(() => expect(asked('CaptureStart')).toHaveLength(1))
    expect(asked('CaptureStart')[0]).toEqual([node, 100, 30, 'captures/orders-stream.csv'])
  })

  it('shows the recording as it runs, with a way to stop it', async () => {
    open(view({ phase: 'recording', canRecord: false, max: 100, forSeconds: 30, count: 37, elapsed: 12, percent: 37 }))

    expect(await screen.findByText('37 of 100 messages')).toBeTruthy()
    expect(screen.getByText('12 s of 30 s')).toBeTruthy()
    expect(screen.getByRole('progressbar', { name: 'How far the recording has come' }).getAttribute('aria-valuenow')).toBe('37')
    await fireEvent.click(screen.getByRole('button', { name: /Stop/ }))

    expect(asked('CaptureStop')).toEqual([[node]])
  })

  it('says what was recorded and why it stopped, and offers edit, send and discard', async () => {
    open(recorded({ file: 'captures/orders.csv' }))

    expect(await screen.findByText('Recorded 2 messages (stopped at the count)')).toBeTruthy()
    expect(screen.getByText('captures/orders.csv')).toBeTruthy()
    for (const name of ['Edit…', 'Send to…', 'Use as data', 'Discard']) expect(screen.getByRole('button', { name })).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Discard' }))

    expect(asked('CaptureDiscard')).toEqual([[node]])
  })
})

// Before: n/a. What a live feed showed could be copied out, but not kept, corrected and sent on.
describe('editing the recorded messages', () => {
  async function editor(v = recorded()) {
    open(v)
    await fireEvent.click(await screen.findByRole('button', { name: 'Edit…' }))
    return await screen.findByRole('dialog', { name: 'Edit messages' })
  }

  it('lists every message with a tick, so an unticked one is not sent', async () => {
    const dialog = await editor()

    await fireEvent.click(within(dialog).getByRole('checkbox', { name: 'Send message 2' }))

    expect(asked('CaptureInclude')).toEqual([[node, 2, false]])
    expect(within(dialog).getByText('2 messages')).toBeTruthy()
  })

  it('opens a message to change it, and marks an edited one with a way back', async () => {
    const dialog = await editor(recorded({ edited: 1, messages: [message(1, '{"id":1}'), message(2, '{"id":99}', { origin: 'edited' })] }))

    await fireEvent.click(within(dialog).getByRole('button', { name: 'Edit message 1' }))
    await fireEvent.input(within(dialog).getByRole('textbox', { name: 'Message 1' }), { target: { value: '{"id":7}' } })
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Undo the changes to message 2' }))

    expect(asked('CaptureSetBody')).toEqual([[node, 1, '{"id":7}']])
    expect(asked('CaptureUndo')).toEqual([[node, 2]])
    expect(within(dialog).getByText('edited')).toBeTruthy()
  })

  it('removes a message and adds one of your own at the end', async () => {
    const dialog = await editor()

    await fireEvent.click(within(dialog).getByRole('button', { name: 'Delete message 1' }))
    const add = within(dialog).getByRole('button', { name: 'Add at the end' }) as HTMLButtonElement
    expect(add.disabled).toBe(true)
    await fireEvent.input(within(dialog).getByRole('textbox', { name: 'Add your own message' }), { target: { value: '{"id":"TEST"}' } })
    await fireEvent.click(add)

    expect(asked('CaptureRemove')).toEqual([[node, 1]])
    await waitFor(() => expect(asked('CaptureAdd')).toEqual([[node, 0, '{"id":"TEST"}']]))
  })

  it('says a message that holds a masked secret will not be sent', async () => {
    const dialog = await editor(recorded({ masked: 1, messages: [message(1, 'token ••••••', { masked: true })] }))

    expect(within(dialog).getByText('holds a masked secret')).toBeTruthy()
  })

  it('saves the ticked messages to a file of the collection', async () => {
    const dialog = await editor()

    await fireEvent.click(within(dialog).getByRole('button', { name: 'Save' }))

    expect(asked('CaptureSave')).toEqual([[node, 'captures/orders-stream.csv']])
  })
})

// Before: n/a. A recorded stream could only be copied out as text, so playing it into a test environment meant a script.
describe('sending the recorded messages on', () => {
  async function sender(v = recorded()) {
    open(v)
    await fireEvent.click(await screen.findByRole('button', { name: 'Send to…' }))
    return await screen.findByRole('dialog', { name: 'Send recorded messages' })
  }

  it('starts as a dry run, so nothing is sent until the person turns it off', async () => {
    const dialog = await sender()
    const go = within(dialog).getByRole('button', { name: 'List what would be sent' })

    await fireEvent.click(go)

    expect(asked('CaptureSend')).toEqual([[node, 'orders/sink', 0, true]])
  })

  it('sends for real once Dry run is off, to the chosen request and only the first messages asked for', async () => {
    const dialog = await sender()

    await fireEvent.change(within(dialog).getByRole('combobox'), { target: { value: 'orders/fixed' } })
    await fireEvent.click(within(dialog).getByRole('radio', { name: 'Only the first' }))
    await fireEvent.input(within(dialog).getByRole('textbox', { name: 'How many messages' }), { target: { value: '1' } })
    await fireEvent.click(within(dialog).getByRole('checkbox', { name: /Dry run/ }))
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Send 1 message' }))

    expect(asked('CaptureSend')).toEqual([[node, 'orders/fixed', 1, false]])
    expect(within(dialog).getByText(/does not read/)).toBeTruthy()
  })

  it('lists what would be sent and what is skipped, with how it came out', async () => {
    const dialog = await sender(
      recorded({
        report: {
          to: 'Orders sink', dry: true, more: 0, sent: 1, skipped: 1, invalid: 0, failed: 0, left: 0, problem: '',
          lines: [{ number: 1, body: '{"id":1}', result: 'would', why: '' }, { number: 2, body: 'token ••••••', result: 'skipped', why: 'holds a masked secret' }],
        },
      }),
    )

    expect(within(dialog).getByText('would send')).toBeTruthy()
    expect(within(dialog).getByText('skipped: holds a masked secret')).toBeTruthy()
    expect(within(dialog).getByText('1 of 2 messages would be sent to Orders sink. 1 skipped (holds a masked secret), 0 failed.')).toBeTruthy()
  })

  it('says how a real send went and closes with Done, which also clears the report', async () => {
    const dialog = await sender(
      recorded({ report: { to: 'Orders sink', dry: false, more: 0, sent: 1, skipped: 0, invalid: 0, failed: 1, left: 0, problem: '', lines: [{ number: 1, body: 'a', result: 'sent', why: '' }, { number: 2, body: 'b', result: 'failed', why: 'the sink said no' }] } }),
    )

    expect(within(dialog).getByText('Sent 1 of 2 to Orders sink. 1 failed.')).toBeTruthy()
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Done' }))

    expect(asked('CaptureDismiss')).toEqual([[node]])
  })

  it('says so when there is no other request that can take the messages', async () => {
    const dialog = await sender(recorded({ targets: [] }))

    expect(within(dialog).getByText(/no other message request that sends a message/)).toBeTruthy()
    expect((within(dialog).getByRole('button', { name: 'List what would be sent' }) as HTMLButtonElement).disabled).toBe(true)
  })
})

// Before: n/a. A recording could be saved and sent on, but not offered as the data of a request.
describe('using a recording as data', () => {
  it('asks Go to save the recording and open the choice of the request', async () => {
    open(recorded())

    await fireEvent.click(await screen.findByRole('button', { name: 'Use as data' }))

    expect(asked('CaptureUseAsData')).toEqual([[node]])
  })

  it('makes a new data file query named after the file unless an existing request is chosen', async () => {
    open(recorded({ file: 'captures/orders.csv', data: { file: 'captures/orders.csv', name: 'orders', requests: [{ path: 'reports/sales', name: 'Sales', protocol: 'csv', note: '', needs: '' }] } }))

    const dialog = await screen.findByRole('dialog', { name: 'Use as data' })
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Use as data' }))
    await fireEvent.change(within(dialog).getByRole('combobox'), { target: { value: 'reports/sales' } })
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Use as data' }))

    await waitFor(() => expect(asked('CaptureUseData')).toHaveLength(2))
    expect(asked('CaptureUseData')).toEqual([[node, '', 'orders'], [node, 'reports/sales', '']])
  })

  it('closes the choice in Go and leaves the file when it is cancelled', async () => {
    open(recorded({ data: { file: 'captures/orders.csv', name: 'orders', requests: [] } }))

    const dialog = await screen.findByRole('dialog', { name: 'Use as data' })
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))

    expect(asked('CaptureCloseData')).toEqual([[node]])
  })
})

// Before: a dry run counted every message as one that would be sent, so a text line for a JSON destination went unnoticed.
describe('a message that is not valid for the destination', () => {
  it('is listed as skipped with why, counted apart in the sentence, and the destination says what it needs', async () => {
    const needs = 'This request sends JSON, so a message must be valid JSON; the dry run says which are not.'
    open(
      recorded({
        targets: [{ path: 'orders/json', name: 'JSON sink', protocol: 'ws', note: '', needs }],
        report: {
          to: 'JSON sink', dry: true, more: 0, sent: 1, skipped: 0, invalid: 1, failed: 0, left: 0, problem: '',
          lines: [{ number: 1, body: '{"id":1}', result: 'would', why: '' }, { number: 2, body: 'just text', result: 'invalid', why: 'not valid JSON, which this destination sends (invalid character)' }],
        },
      }),
    )
    await fireEvent.click(await screen.findByRole('button', { name: 'Send to…' }))
    const dialog = await screen.findByRole('dialog', { name: 'Send recorded messages' })

    expect(within(dialog).getByText(needs)).toBeTruthy()
    expect(within(dialog).getByText('skipped: not valid JSON, which this destination sends (invalid character)')).toBeTruthy()
    expect(within(dialog).getByText('1 of 2 messages would be sent to JSON sink. 1 skipped (not valid for the destination), 0 failed.')).toBeTruthy()
  })
})

// Before: yesterday's recording could only be sent again from the command line.
describe('sending a capture file of the collection', () => {
  it('opens the same dialog on the file, sends through the collection and offers no editing of the messages', async () => {
    const token = 'replay:C1:captures/day.csv'
    render(CaptureSendDialog, { capture: recorded({ node: token, file: 'captures/day.csv', messages: [] }), sender: fileSender(token), onclose: () => {} })

    const dialog = await screen.findByRole('dialog', { name: 'Send recorded messages' })
    await fireEvent.click(within(dialog).getByRole('button', { name: 'List what would be sent' }))

    expect(within(dialog).getByText('captures/day.csv · 2 messages')).toBeTruthy()
    expect(within(dialog).queryByRole('button', { name: 'Edit messages…' })).toBeNull()
    expect(within(dialog).getByRole('radio', { name: 'All 2' })).toBeTruthy()
    expect(fake.callsTo('CollectionService.ReplaySend')).toEqual([[token, 'orders/sink', 0, true]])
    expect(asked('CaptureSend')).toEqual([])
  })

  it('says it is reading the file, and why a file could not be read', async () => {
    render(CaptureSendDialog, { capture: recorded({ node: 'replay:C1:a.csv', file: 'a.csv', count: 0, ticked: 0, busy: 'reading' }), sender: fileSender('replay:C1:a.csv'), onclose: () => {} })
    expect(await screen.findByText('Reading the file…')).toBeTruthy()
    cleanup()

    render(CaptureSendDialog, { capture: recorded({ node: 'replay:C1:a.csv', file: 'a.csv', count: 0, ticked: 0, problem: 'The file could not be read: not a capture file' }), sender: fileSender('replay:C1:a.csv'), onclose: () => {} })

    expect((await screen.findByRole('alert')).textContent).toContain('not a capture file')
  })
})

// Before: a real send had no progress, only Stop.
describe('a send under way', () => {
  it('says how many of how many have been sent, and stops after the message it is on', async () => {
    render(CaptureSendDialog, { capture: recorded({ busy: 'sending', sentDone: 12, sentOf: 40 }), sender: recordingSender(node), onclose: () => {} })

    const dialog = await screen.findByRole('dialog', { name: 'Send recorded messages' })
    const bar = within(dialog).getByRole('progressbar', { name: 'How far the send has come' })
    await fireEvent.click(within(dialog).getByRole('button', { name: 'Stop' }))

    expect(within(dialog).getByText('Sent 12 of 40')).toBeTruthy()
    expect(bar.getAttribute('aria-valuenow')).toBe('30')
    expect(bar.getAttribute('aria-valuetext')).toBe('Sent 12 of 40')
    expect(asked('CaptureCancelSend')).toEqual([[node]])
  })

  it('says checked for a dry run', async () => {
    render(CaptureSendDialog, { capture: recorded({ busy: 'checking', sentDone: 3, sentOf: 4 }), sender: recordingSender(node), onclose: () => {} })

    const dialog = await screen.findByRole('dialog', { name: 'Send recorded messages' })

    expect(within(dialog).getByText('Checked 3 of 4')).toBeTruthy()
  })
})
