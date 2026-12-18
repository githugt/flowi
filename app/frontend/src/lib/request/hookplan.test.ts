import { describe, expect, it } from 'vitest'
import { hookPlan, levelTip, levelWord, stepCount, typeOf, type PlanRow } from './hookplan'

const row = (kind: string, title: string, detail = '', extra: Partial<PlanRow> = {}): PlanRow => ({ kind, title, detail, state: 'idle', ...extra })

describe('typeOf and the level words', () => {
  it('read the type out of a hook row’s detail, and say nothing when there is none', () => {
    expect(typeOf('log · folder hook')).toBe('log')
    expect(typeOf('request hook, not shown here')).toBe('')
  })

  it('have a word and a sentence for every level', () => {
    for (const l of ['collection', 'folder', 'request', 'version'] as const) {
      expect(levelWord(l)).not.toBe('')
      expect(levelTip(l)).toMatch(/\.$/)
    }
  })
})

describe('hookPlan', () => {
  const rows = [
    row('section', 'Pre-hooks'),
    row('node', 'Stamp', 'log · collection hook', { level: 'collection', source: 'flowi.yaml', summary: 'value: stamped' }),
    row('node', 'Wait', 'delay · folder hook', { level: 'folder', source: 'requests/orders/_folder.yaml', summary: 'Wait' }),
    row('api', 'Create an order', 'POST', { method: 'POST', tip: 'https://x.example/orders' }),
    row('section', 'Post-hooks'),
    row('node', 'Note the id', 'log · request hook', { level: 'request', state: 'failed', reason: 'boom', summary: 'value: {{id}}' }),
    row('section', 'After the post-hooks'),
    row('builtin', 'schema', 'learns the body schema'),
  ]

  it('sorts the rows into before, the request, after and the built-in step, in order', () => {
    const plan = hookPlan(rows)

    expect(plan.before.map((s) => s.title)).toEqual(['Stamp', 'Wait'])
    expect(plan.before.map((s) => s.level)).toEqual(['collection', 'folder'])
    expect(plan.request).toEqual({ method: 'POST', url: 'https://x.example/orders' })
    expect(plan.after).toEqual([{ title: 'Note the id', type: 'log', level: 'request', state: 'failed', reason: 'boom', summary: 'value: {{id}}', source: '', inherited: false }])
    expect(plan.before.map((x) => x.inherited)).toEqual([true, true])
    expect(plan.before[0].source).toBe('flowi.yaml')
    // A summary that only repeats the name is not shown twice.
    expect(plan.before[1].summary).toBe('')
    expect(plan.builtin?.title).toBe('schema')
    expect(stepCount(plan)).toBe(3)
  })

  it('puts message hooks apart, and keeps a request with no hooks as just the request', () => {
    const plan = hookPlan([row('section', 'Message hooks (each message)'), row('node', 'Keep', 'log · request hook', { level: 'request' }), row('api', 'Watch', 'GET', { method: 'GET', tip: '' })])

    expect(plan.message).toHaveLength(1)
    expect(plan.before).toEqual([])
    expect(hookPlan([row('api', 'x', '', { method: 'GET', tip: 'u' })]).request?.url).toBe('u')
    expect(stepCount(hookPlan([]))).toBe(0)
  })
})
