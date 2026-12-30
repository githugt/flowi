// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { confirmDeleteSteps } from '$lib/flow/flowDelete'
import { completeFor, helpFor, vocabularyFor } from '$lib/flow/flowfields'
import { openStepTarget } from '$lib/flow/opentarget'
import { keepDismissedNeeds, readDismissedNeeds } from '$lib/home/needsdismissed'
import { KINDS, tile } from '$lib/menu/tiles'
import { fuzzForm } from '$lib/request/fuzzform.svelte'
import { forgetKeptEditors, keptEditors } from '$lib/request/keptEditors'
import { bodyWrap, setBodyWrap } from '$lib/response/bodywrap.svelte'
import { ASK_AFTER_MS, forgetResultTry, requestTry, resultTry } from '$lib/response/resulttry.svelte'
import { copyRunReport } from '$lib/run/runreport'
import { moveRequests, movingWith } from '$lib/tree/move'
import { treeState } from '$lib/tree/treestate.svelte'
import { copy } from '$lib/ui/clip'
import { protocolVerb, verbKey } from '$lib/ui/verbs'
import { avatars } from '$lib/workspaces/avatar.svelte'
import { app } from './app.svelte'
import { busy } from './busy.svelte'
import { dense } from './dense'
import { exampleChanges } from './examplechanges.svelte'
import { ui } from './ui.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  localStorage.clear()
  ui.dialog = null
  fake.answer('WorkspaceService.Inside', () => [])
  app.tabs = []
  app.marked = []
})
afterEach(() => vi.useRealTimers())

const confirmNow = () => (ui.dialog as unknown as { done: () => void }).done()

// Before: no test imported any of these modules.
describe('deleting and opening steps', () => {
  it('asks before deleting, saying who reads the step, and deletes only on yes', async () => {
    fake.answer('FlowService.DeleteImpact', () => ({ steps: 1, readBy: ['pay'] }))

    await confirmDeleteSteps('f:1', ['login'])

    expect(ui.dialog?.title).toBe('Delete step')
    expect((ui.dialog as { text: string }).text).toContain('pay')
    expect(fake.called('FlowService.DeleteSelected')).toBe(false)
    confirmNow()
    expect(fake.called('FlowService.DeleteSelected', 'f:1')).toBe(true)
  })

  it('still asks when the impact cannot be read, and asks nothing for an empty selection', async () => {
    fake.answer('FlowService.DeleteImpact', () => Promise.reject(new Error('gone')))

    await confirmDeleteSteps('f:1', [])
    expect(ui.dialog).toBeNull()
    await confirmDeleteSteps('f:1', ['a', 'b'])

    expect(ui.dialog?.title).toBe('Delete steps')
  })

  it('says why a step cannot be opened', async () => {
    const toast = vi.spyOn(ui, 'toast')
    fake.answer('FlowService.TargetOf', () => '')

    await openStepTarget('f:1', 'wait')

    expect(toast).toHaveBeenCalledWith('This step does not call a request or a flow.', 'error')
    toast.mockRestore()
  })

  it('completes and explains the fields of a step', async () => {
    fake.answer('SystemService.ExpressionVocabulary', () => [{ insert: 'response', detail: '' }])
    fake.answer('FlowService.ExpressionNames', () => [{ insert: 'nodes', detail: '' }])

    expect((await vocabularyFor('f:1', 'flow.check')()).map((i) => i.insert)).toEqual(['nodes', 'response'])
    await completeFor('f:1')('no', 2)
    expect(fake.called('FlowService.Complete', 'f:1', 'no', 2)).toBe(true)
    expect([helpFor('if', { name: 'when', kind: 'expr' }), helpFor('batch', { name: 'over', kind: 'text' }), helpFor('log', { name: 'value', kind: 'text' })]).toEqual(['flow.check', 'flow.collection', 'flow.template'])
  })
})

describe('moving requests', () => {
  it('asks when Go has a question, keeps the edits, then moves', async () => {
    fake.answer('WorkspaceService.MoveQuestion', () => ({ title: 'Move to Shop', text: 'Two flows read it.', action: 'Move' }))
    fake.answer('RequestService.Keep', () => true)

    await moveRequests(['r:1'], 'c:2')
    expect(fake.called('WorkspaceService.MoveInto')).toBe(false)
    confirmNow()

    await vi.waitFor(() => expect(fake.called('WorkspaceService.MoveInto', ['r:1'], 'c:2')).toBe(true))
  })

  it('does not move when an edit cannot be kept', async () => {
    fake.answer('WorkspaceService.MoveQuestion', () => ({ text: '' }))
    fake.answer('RequestService.Keep', () => false)

    await moveRequests(['r:1'], 'c:2')

    expect(fake.called('WorkspaceService.MoveInto')).toBe(false)
  })

  it('moves every marked row when the dragged one is marked', () => {
    app.marked = ['r:1', 'r:2']

    expect(movingWith('r:2')).toEqual(['r:1', 'r:2'])
    expect(movingWith('r:9')).toEqual(['r:9'])
  })
})

describe('what the window remembers', () => {
  it('keeps dismissed notices, and survives a broken value', () => {
    keepDismissedNeeds(new Set(['a']))
    expect([...readDismissedNeeds()]).toEqual(['a'])
    keepDismissedNeeds(new Set())
    expect(localStorage.length).toBe(0)
    localStorage.setItem('flowi.home.needs.dismissed', '{not json')
    expect(readDismissedNeeds().size).toBe(0)
  })

  it('keeps the line wrap choice and the folded tree rows', () => {
    setBodyWrap(false)
    expect([bodyWrap.on, localStorage.getItem('flowi.bodyWrap')]).toEqual([false, 'off'])

    treeState.toggle('c:1')
    expect(treeState.isOpen('c:1')).toBe(false)
    treeState.toggle('c:1')
    expect(treeState.isOpen('c:1')).toBe(true)
  })

  it('keeps one fuzz form for each request, and forgets the editors of a closed one', () => {
    expect(fuzzForm('r:1')).toBe(fuzzForm('r:1'))
    expect(fuzzForm('r:1')).not.toBe(fuzzForm('r:2'))
    keptEditors.set('r:1/body', { doc: '', history: null, selection: null, scroll: 0 })
    keptEditors.set('r:2/body', { doc: '', history: null, selection: null, scroll: 0 })

    forgetKeptEditors('r:1/')

    expect([...keptEditors.keys()]).toEqual(['r:2/body'])
  })

  it('reads the avatar of the open workspace again after choosing one', async () => {
    fake.answer('WorkspaceListService.List', () => [{ name: 'a', open: false, avatar: 'cat' }, { name: 'b', open: true, avatar: 'owl' }])
    const was = avatars.changes

    await avatars.choose('b', 'owl')

    expect([avatars.open, avatars.changes]).toEqual(['owl', was + 1])
    expect(fake.called('WorkspaceListService.SetAvatar', 'b', 'owl')).toBe(true)
  })
})

describe('the rest', () => {
  it('drops the values of a map that are not there', () => {
    expect(dense({ a: 1, b: undefined })).toEqual({ a: 1 })
  })

  it('names verbs and protocols as the badges do', () => {
    expect([verbKey('get'), verbKey('brew'), protocolVerb('servicebus'), protocolVerb('amqp10'), protocolVerb('kafka')]).toEqual(['GET', 'OTHER', 'BUS', 'AMQP1', 'KAFKA'])
  })

  it('builds a menu tile of a kind, and counts changes to examples', () => {
    const run = vi.fn()
    expect(tile('flow', run)).toEqual({ ...KINDS.flow, kind: 'flow', run })
    const was = exampleChanges.count
    exampleChanges.noted()
    expect(exampleChanges.count).toBe(was + 1)
  })

  it('copies a run report and says why it cannot', async () => {
    const toast = vi.spyOn(ui, 'toast')
    fake.answer('FlowService.RunBugReport', () => ({ text: 'the report', masked: 1 }))
    await copyRunReport('f:1', 'r1', '', '')
    expect(fake.copied).toEqual(['the report'])
    fake.answer('FlowService.RunBugReport', () => Promise.reject(new Error('that run is gone')))

    await copyRunReport('f:1', 'r2', '', '')

    expect(toast.mock.lastCall).toEqual(['that run is gone', 'error'])
    toast.mockRestore()
  })

  it('says copied in place when asked to, without a toast', async () => {
    const toast = vi.spyOn(ui, 'toast')

    expect(await copy('x', 'the path', '', true)).toBe(true)

    expect(toast).not.toHaveBeenCalled()
    expect(ui.said).toContain('path')
    toast.mockRestore()
  })

  it('counts the calls still waiting and goes quiet when they end', () => {
    vi.useFakeTimers()
    const end = busy.begin('RequestService.Send')
    vi.advanceTimersByTime(30_000)
    expect([busy.state.count, busy.state.level === 'idle']).toEqual([1, false])
    expect(busy.diagnostics()).toContain('RequestService.Send')

    end()

    expect([busy.state.count, busy.state.level]).toEqual([0, 'idle'])
  })

  it('drops the answer to an older question about the rules', async () => {
    vi.useFakeTimers()
    let answer!: (v: unknown) => void
    fake.answer('RequestService.TryResult', () => new Promise((r) => (answer = r)))
    requestTry('r:9', 'first')
    await vi.advanceTimersByTimeAsync(ASK_AFTER_MS)
    const older = answer
    requestTry('r:9', 'second')
    await vi.advanceTimersByTimeAsync(ASK_AFTER_MS)
    answer({ at: '10:01' })
    older({ at: '09:00' })
    await vi.advanceTimersByTimeAsync(0)

    expect(resultTry('r:9')?.at).toBe('10:01')
    forgetResultTry('r:9')
    expect(resultTry('r:9')).toBeNull()
  })
})
