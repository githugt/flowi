import { describe, expect, it } from 'vitest'
import { flowFill, groupPipeline, toneOf } from './pipelinegroups'

const step = (kind: string, title: string, state = 'passed') => ({ kind, title, state })

describe('groupPipeline', () => {
  it('puts the steps under each heading in a card of their own', () => {
    const rows = [step('section', 'Post-hooks', ''), step('node', 'log'), step('node', 'assert'), step('section', 'After the post-hooks', ''), step('builtin', 'schema')]

    const groups = groupPipeline(rows)

    expect(groups.map((g) => [g.title, g.steps.map((s) => s.title)])).toEqual([
      ['Post-hooks', ['log', 'assert']],
      ['After the post-hooks', ['schema']],
    ])
  })

  it('keeps the request out of the hooks around it', () => {
    const rows = [step('section', 'Pre-hooks', ''), step('node', 'login'), step('api', 'GET /x'), step('section', 'Post-hooks', ''), step('node', 'check')]

    const groups = groupPipeline(rows)

    expect(groups.map((g) => g.title)).toEqual(['Pre-hooks', '', 'Post-hooks'])
  })

  it('drops a heading with no steps', () => {
    expect(groupPipeline([step('section', 'Post-hooks', '')])).toEqual([])
  })

  it('tells how each card went', () => {
    const rows = [step('section', 'A', ''), step('node', 'x'), step('section', 'B', ''), step('node', 'y', 'failed'), step('section', 'C', ''), step('builtin', 'z', 'not-run'), step('section', 'D', ''), step('node', 'w', 'idle')]

    expect(groupPipeline(rows).map((g) => g.tone)).toEqual(['passed', 'failed', 'off', ''])
  })
})

describe('flowFill', () => {
  it('reaches the last step that passed', () => {
    expect(flowFill(['passed', 'passed', 'idle', 'idle'])).toEqual({ ok: 1, bad: -1 })
    expect(flowFill(['passed', 'passed', 'passed'])).toEqual({ ok: 2, bad: -1 })
  })

  it('reaches the step that is running', () => {
    expect(flowFill(['passed', 'passed', 'running', 'idle'])).toEqual({ ok: 2, bad: -1 })
  })

  // Before: the line ran past a failure to the last step, so a failed run looked as if everything after it had run too.
  it('goes red from the last step that passed to the one that failed, and no further', () => {
    expect(flowFill(['passed', 'passed', 'failed', 'idle', 'idle'])).toEqual({ ok: 1, bad: 2 })
    expect(flowFill(['failed', 'idle'])).toEqual({ ok: -1, bad: 0 })
  })

  it('is empty before anything has run, and for a response saved earlier', () => {
    expect(flowFill(['idle', 'idle', 'idle'])).toEqual({ ok: -1, bad: -1 })
    expect(flowFill(['idle', 'idle', 'saved'])).toEqual({ ok: -1, bad: -1 })
  })

  it('leaves out a step that is paused after the ones that ran', () => {
    expect(flowFill(['passed', 'passed', 'not-run'])).toEqual({ ok: 1, bad: -1 })
  })
})

describe('a step that comes from an earlier send', () => {
  it('does not make its card read as passed', () => {
    expect(toneOf([{ kind: 'builtin', title: 'schema', state: 'saved' }])).toBe('')
  })
})
