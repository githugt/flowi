// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { mount, unmount, flushSync } from 'svelte'
import PastRuns from './PastRuns.svelte'
import strip from './PastRuns.svelte?raw'
import chart from './TimingChart.svelte?raw'
import editor from './FlowEditor.svelte?raw'
import type { HistoryRow } from '$lib/app/types'

const row = (id: string, over: Partial<HistoryRow>): HistoryRow =>
  ({ id, label: id, status: 'passed', failed: false, counted: true, day: 'Today', clock: '15:30:00', short: '15:30', took: '1.90 s', ms: 1900, env: '', source: 'you', who: 'you', note: '', title: `15:30: passed in 1.90 s, started by you`, failedStep: '', at: 0, of: 0, ...over }) as HistoryRow

// Newest first, as the history is kept.
const runs = [row('c', { status: 'failed', failed: true, ms: 900, title: '15:32: failed in 0.90 s, started by you' }), row('b', {}), row('a', { ms: 2400 })]

function mounted(shown: string | null, picks: string[] = []) {
  const target = document.createElement('div')
  document.body.append(target)
  const c = mount(PastRuns, { target, props: { runs, shown, onpick: (id: string) => picks.push(id) } })
  flushSync()
  return { target, done: () => unmount(c) }
}

// Before: the past runs could only be read in the footer's Runs tab, away from the flow.
describe('Past runs', () => {
  it('Given three runs Then a bar each, oldest first, named in words', () => {
    const { target, done } = mounted(null)

    const labels = [...target.querySelectorAll('button')].map((b) => b.getAttribute('aria-label'))

    expect(labels).toEqual(['15:30: passed in 1.90 s, started by you', '15:30: passed in 1.90 s, started by you', '15:32: failed in 0.90 s, started by you'])
    done()
  })
  it('Given a failed run Then it is shown by a cross and a hatch as well as by colour', () => {
    const { target, done } = mounted(null)

    const failed = target.querySelector('.run.failed')!

    expect(failed.querySelector('.mark')?.textContent).toBe('✕')
    expect(target.querySelector('.run:not(.failed) .mark')?.textContent).toBe('✓')
    expect(strip).toContain('repeating-linear-gradient')
    done()
  })
  it('Given a run that did not finish Then it has a question mark and not a tick', () => {
    // Before: a run with no ending was not "failed", so it was drawn green with a tick.
    const target = document.createElement('div')
    const c = mount(PastRuns, { target, props: { runs: [row('x', { status: '', unsettled: true })], shown: null, onpick: () => {} } })
    flushSync()

    expect(target.querySelector('.run.unsettled .mark')?.textContent).toBe('?')
    unmount(c)
  })
  it('Given a bar is picked Then its run is the one asked for', () => {
    const picks: string[] = []
    const { target, done } = mounted(null, picks)

    ;(target.querySelectorAll('button')[0] as HTMLButtonElement).click()

    expect(picks).toEqual(['a'])
    done()
  })
  it('Given the strip Then it is one tab stop and the arrows move along it', () => {
    const { target, done } = mounted(null)
    const buttons = [...target.querySelectorAll('button')]

    expect(buttons.filter((b) => b.tabIndex === 0)).toHaveLength(1)
    expect(buttons[2].tabIndex).toBe(0)
    buttons[2].dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true, cancelable: true }))
    flushSync()
    expect(document.activeElement).toBe(buttons[1])
    done()
  })
  it('Given a run is shown Then it is the pressed one, and its title is said under the strip', () => {
    const { target, done } = mounted('c')

    expect(target.querySelector('.run.on')?.getAttribute('aria-pressed')).toBe('true')
    expect(target.querySelector('.caption')?.textContent).toBe('15:32: failed in 0.90 s, started by you')
    done()
  })
})

describe('the flow opens with its facts, timing and past runs', () => {
  it('Given the flow Then the header has the facts line from Go, left out with no runs by Go itself', () => {
    expect(editor).toContain('{#if !embedded && view.facts && !(editing && failedSteps.length)}<span class="facts">{view.facts}</span>{/if}')
  })
  it('Given a run Then the timing chart has a bar for each step, placed by start and labelled in ms', () => {
    expect(chart).toContain('style:left="{r.left}%"')
    expect(chart).toContain('Math.round(b.endMs - b.startMs)} ms')
  })
  it('Given a bar is picked Then the canvas draws that run, and the same bar again goes back to live', () => {
    expect(editor).toContain('<PastRuns runs={historyRows} {shown} onpick={(id) => toggleShownRun(node, id)} />')
  })
})
