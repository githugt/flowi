// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { runner } from './runnerstate.svelte'
import { load } from './loadstate.svelte'
import type { LoadView } from '$lib/app/types'
import type { RunWindow } from './runner'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Run tab's state lives outside the tab, so an answer that comes late (after the tab closed, or after a newer event)
// must not put an old run back on screen.

const win = (patch: Partial<RunWindow> = {}): RunWindow => ({ rev: 1, phase: 'ready', title: 'Orders', ...patch }) as unknown as RunWindow

beforeEach(() => {
  runner.forget()
  fake.reset()
  fake.answer('RunnerService.Close', () => undefined)
})

describe('the Run tab state', () => {
  it('Given a row When the window opens Then Go is asked for it and what it answers is shown', async () => {
    fake.answer('RunnerService.Open', () => win({ rev: 3, title: 'Checkout' }))

    await runner.open('c:C1', 'sequence')

    expect(fake.callsTo('RunnerService.Open')).toEqual([['c:C1', 'sequence']])
    expect((runner.view as unknown as { title: string }).title).toBe('Checkout')
    expect(runner.failed).toBe('')
    expect(runner.running).toBe(false)
  })

  it('Given requests picked one by one When the window opens Then the group is asked for in the order given', async () => {
    fake.answer('RunnerService.OpenGroup', () => win())

    await runner.openGroup(['r:C1:R2', 'r:C1:R1'], 'Checkout', '')

    expect(fake.callsTo('RunnerService.OpenGroup')).toEqual([[['r:C1:R2', 'r:C1:R1'], 'Checkout', '']])
  })

  it('Given Go refuses to open When the window is asked for Then the reason is kept and no window shows', async () => {
    fake.answer('RunnerService.Open', () => Promise.reject(new Error('that row has nothing to run')))

    await runner.open('c:C1', '')

    expect(runner.failed).toContain('that row has nothing to run')
    expect(runner.view).toBeNull()
  })

  it('Given a run is going When Go says it finished Then the finished hook hears of it once', async () => {
    fake.answer('RunnerService.Open', () => win({ rev: 1, phase: 'running' }))
    const finished = vi.fn()
    runner.onfinished = finished
    await runner.open('c:C1', '')
    expect(runner.running).toBe(true)

    fake.emit('runner', win({ rev: 2, phase: 'finished' }))
    fake.emit('runner', win({ rev: 2, phase: 'finished' }))

    expect(finished).toHaveBeenCalledTimes(1)
    expect(runner.running).toBe(false)
    runner.onfinished = undefined
  })

  it('Given an answer older than what is shown When it arrives late Then it is dropped', async () => {
    // Before: a start answered "running" after a quick run had already said "finished", and the finished run showed as going.
    fake.answer('RunnerService.Open', () => win({ rev: 1, phase: 'ready' }))
    await runner.open('c:C1', '')
    fake.emit('runner', win({ rev: 5, phase: 'finished' }))

    await runner.call(Promise.resolve(win({ rev: 4, phase: 'running' })))

    expect((runner.view as unknown as { phase: string }).phase).toBe('finished')
    expect(runner.running).toBe(false)
  })

  it('Given the tab was closed When an answer to the old window arrives Then it is not shown', async () => {
    fake.answer('RunnerService.Open', () => win())
    await runner.open('c:C1', '')
    const slow = fake.deferred<RunWindow>()
    const pending = runner.call(slow.promise)

    runner.forget()
    slow.resolve(win({ rev: 9, phase: 'running' }))
    await pending

    expect(runner.view).toBeNull()
    expect(runner.running).toBe(false)
  })

  it('Given a cancelled call When it fails Then no error is shown for it', async () => {
    fake.answer('RunnerService.Open', () => win())
    await runner.open('c:C1', '')

    const cancelled = new Error('the call was cancelled')
    cancelled.name = 'CancelError'

    await runner.call(Promise.reject(cancelled))

    expect(runner.failed).toBe('')
  })

  it('Given a start When it is asked Then starting is on until Go answers, and off after a refusal that says why', async () => {
    fake.answer('RunnerService.Open', () => win())
    await runner.open('c:C1', '')
    const slow = fake.deferred<RunWindow>()

    const started = runner.start(() => slow.promise)
    expect(runner.starting).toBe(true)
    slow.reject(new Error('an environment is missing'))
    await started

    expect(runner.starting).toBe(false)
    expect(runner.failed).toContain('an environment is missing')
  })

  it('Given the tab is closed When the state is forgotten Then Go closes the window, the listener goes and nothing is kept', async () => {
    fake.answer('RunnerService.Open', () => win({ phase: 'running' }))
    await runner.open('c:C1', '')
    runner.picked = 'step-1'

    runner.forget()

    expect(fake.called('RunnerService.Close')).toBe(true)
    expect(runner.view).toBeNull()
    expect(runner.picked).toBe('')
    expect(runner.pickedCall).toBe(-1)
    expect(fake.listeners('runner')).toBe(0)
  })

  it('Given the window is opened twice When it is opened again Then there is one listener, not two', async () => {
    fake.answer('RunnerService.Open', () => win())

    await runner.open('c:C1', '')
    await runner.open('c:C2', '')

    expect(fake.listeners('runner')).toBe(1)
  })
})

describe('the load test state', () => {
  const view = (phase: string): LoadView => ({ phase }) as unknown as LoadView

  it('Given a test going in Go When the tab opens late Then it asks where the test stands and follows its events', async () => {
    fake.answer('RunnerService.LoadState', () => view('running'))

    await load.watch()
    expect(load.running).toBe(true)
    fake.emit('load', view('finished'))

    expect(load.running).toBe(false)
  })

  it('Given Go cannot say where the test stands When the tab opens Then the form shows anyway', async () => {
    fake.answer('RunnerService.LoadState', () => Promise.reject(new Error('no test')))

    await expect(load.watch()).resolves.toBeUndefined()
  })

  it('Given Go refuses to start When Start is pressed Then the reason is kept for the form', async () => {
    fake.answer('RunnerService.StartLoad', () => Promise.reject(new Error('the load test needs a request')))

    await load.start()

    expect(load.refused).toContain('the load test needs a request')
  })

  it('Given a refusal before When a start works Then the old refusal is cleared', async () => {
    load.refused = 'old'
    fake.answer('RunnerService.StartLoad', () => view('running'))

    await load.start()

    expect(load.refused).toBe('')
    expect(load.running).toBe(true)
  })

  it('Given Clear When it is pressed Then Go forgets the test and the view is what Go answers', async () => {
    fake.answer('RunnerService.ForgetLoad', () => view('idle'))

    await load.clear()

    expect(fake.called('RunnerService.ForgetLoad')).toBe(true)
    expect(load.view).toEqual(view('idle'))
  })

  it('Given Cancel When it is pressed Then Go is asked to cancel', () => {
    load.cancel()

    expect(fake.called('RunnerService.CancelLoad')).toBe(true)
  })
})
