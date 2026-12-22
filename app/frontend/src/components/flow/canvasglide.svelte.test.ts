// @vitest-environment happy-dom
import { flushSync, mount, unmount } from 'svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import Canvas from './Canvas.svelte'
import type { Diagram, Unit } from '$lib/app/types'

const unit = (id: string, x: number) => ({ id, kind: 'request', x, y: 0, w: 100, h: 40, nodes: [id], types: ['request'] }) as unknown as Unit
const flow = (...units: Unit[]) => ({ units, edges: [], lanes: [] }) as unknown as Diagram

const places = (root: Element) => [...root.querySelectorAll('.unit')].map((u) => `${u.getAttribute('data-unit')} ${u.getAttribute('transform')}${u.classList.contains('fresh') ? ' fresh' : ''}`).sort()

afterEach(() => {
  document.documentElement.removeAttribute('style')
  document.body.innerHTML = ''
  vi.unstubAllGlobals()
})

describe('a step added to the flow on screen', () => {
  // Before: every card was at its new place in one frame, and it was hard to tell which one was new.
  it('glides the cards to their places and marks the new one while it fades in', () => {
    let frame: FrameRequestCallback = () => {}
    vi.stubGlobal('requestAnimationFrame', (f: FrameRequestCallback) => ((frame = f), 1))
    vi.stubGlobal('cancelAnimationFrame', () => {})
    document.documentElement.style.setProperty('--t-slow', '280ms')
    const none = () => {}
    const props = $state({ diagram: flow(unit('login', 0), unit('pay', 100)), cards: {}, selection: [], statuses: {}, results: {}, slot: null, actions: { onselect: none, onconnect: none, oncollapse: none, ondrag: none, ondrop: none, oncancel: none } })
    const canvas = mount(Canvas, { target: document.body, props })
    flushSync()

    props.diagram = flow(unit('login', 0), unit('create', 100), unit('pay', 200))
    flushSync()
    const start = places(document.body)
    frame(1000)
    frame(1280)
    flushSync()
    const end = places(document.body)

    expect(start).toEqual(['create translate(100 0) fresh', 'login translate(0 0)', 'pay translate(100 0)'])
    expect(end).toEqual(['create translate(100 0)', 'login translate(0 0)', 'pay translate(200 0)'])
    unmount(canvas)
  })
})
