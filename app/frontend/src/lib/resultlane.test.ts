import { describe, expect, it } from 'vitest'
import { bodyPathOf, checkFromValue, extractLive, laneSummary, laneVerdict, outcomeChip, outcomeNameFrom, resultsChip, routedText, routeEntries, type ResultTry, type RouteChoice } from './resultlane'

const tried = (over: Partial<ResultTry> = {}): ResultTry => ({
  at: '10:00:01',
  passed: true,
  checks: [],
  extracts: [],
  outcomes: [],
  taken: [],
  ...over,
})

describe('the result lane summary', () => {
  it('counts the checks that pass and says which values are set', () => {
    // Before: an extraction showed what the last send took, and nothing at all for one written after it.
    const t = tried({
      checks: [{ line: 'status == 200', verdict: 'passed', note: '' }, { line: 'body.ok == false', verdict: 'failed', note: '' }, { line: 'vars.x == 1', verdict: 'unknown', note: '' }],
      extracts: [{ name: 'token', found: true, value: 'abc', note: '' }, { name: 'id', found: true, value: '7', note: '' }],
      taken: ['success', 'ok'],
    })

    expect(laneSummary(t)).toEqual({ checks: '1/3 checks', checksTone: 'bad', extracts: 'sets token, id', extractsOk: true, outcomes: 'routes to success, ok' })
  })

  it('names an extraction that matched nothing and an empty lane', () => {
    const t = tried({ extracts: [{ name: 'token', found: false, value: '', note: 'nothing at $.token' }, { name: 'id', found: true, value: '7', note: '' }] })

    expect(laneSummary(t)).toMatchObject({ checks: '', checksTone: '', extracts: 'token not found, sets id', extractsOk: false, outcomes: 'routes to nothing' })
  })
})

describe('checks that are not judged', () => {
  const check = (verdict: string) => ({ line: 'token != empty', verdict, note: '' })

  it('is not drawn as passing while a check waits for a send', () => {
    // Before: "0/1" was green.
    expect(resultsChip(tried({ checks: [check('unknown')] }))).toMatchObject({ mark: '0/1', unrun: 1, tone: '' })
  })

  it('counts a check the send could not read as failed', () => {
    expect(resultsChip(tried({ checks: [check('error')] }))).toMatchObject({ unrun: 0, tone: 'bad' })
  })
})

describe('the result lane verdict', () => {
  it('says which outcomes the response has and which of them a flow uses', () => {
    // Before: where an outcome led was only in the Used by tab, and a rule nothing used said nothing.
    const t = tried({
      taken: ['failure', 'out-of-stock'],
      outcomes: [
        { name: 'failure', rule: '', verdict: 'matches', note: '', routes: [] },
        { name: 'out-of-stock', rule: 'x', verdict: 'matches', note: '', routes: [{ flow: 'checkout', from: 'pay', to: 'notify-stock' }] },
      ],
    })

    expect(laneVerdict(t)).toBe('This response has the outcomes failure and out-of-stock. A flow would go on: out-of-stock → notify-stock. No arrow uses failure.')
  })

  it('says so when no flow uses the outcome, and when none holds', () => {
    const one = tried({ taken: ['success'], outcomes: [{ name: 'success', rule: '', verdict: 'matches', note: '', routes: [] }] })

    expect(laneVerdict(one)).toBe('This response has the outcome success. No arrow of a flow uses it.')
    expect(laneVerdict(tried())).toContain('No outcome holds')
  })
})

describe('a clicked value in the result lane', () => {
  it('reads the tree path as the expression a check writes', () => {
    expect(bodyPathOf('$')).toBe('body')
    expect(bodyPathOf('$.items[0].sku')).toBe('body.items[0].sku')
    expect(bodyPathOf("$['x-id'].a")).toBe('body["x-id"].a')
    expect(bodyPathOf('/a/b')).toBe('')
  })

  it('suggests a check that the value is what it is now', () => {
    expect(checkFromValue('$.items[0].sku', 'A1')?.line).toBe('body.items[0].sku == "A1"')
    expect(checkFromValue('$.count', 3)?.line).toBe('body.count == 3')
    expect(checkFromValue('$.items', [1, 2])?.line).toBe('len(body.items) == 2')
    expect(checkFromValue('/a/b', 'x')).toBeNull()
    expect(checkFromValue('$.gone', undefined)).toBeNull()
  })

  it('names an outcome from the last word of the path', () => {
    expect(outcomeNameFrom('$.error.out_of_stock')).toBe('out-of-stock')
    expect(outcomeNameFrom('$')).toBe('')
  })
})

const choice = (over: Partial<RouteChoice> = {}): RouteChoice => ({ flowNode: 'f:c:1', flowLabel: 'checkout', from: 'pay', fromName: 'Pay', to: 'ship', toName: 'Ship', ...over })

describe('routeEntries', () => {
  it('groups the steps an arrow could lead to under the step it leaves from', () => {
    // Before: an outcome got an arrow only by dragging from its port in the flow's canvas.
    const got = routeEntries([choice(), choice({ to: 'mail', toName: 'Mail' }), choice({ flowNode: 'f:c:2', flowLabel: 'soak', from: 'again', fromName: 'Again', to: 'done', toName: 'Done' })], 'declined')

    expect(got.map((e) => e.label)).toEqual(['Go on to Ship', 'Go on to Mail', 'Go on to Done'])
    expect(got.map((e) => e.heading)).toEqual(['In checkout, after Pay', undefined, 'In soak, after Again'])
    expect(got[0].title).toContain('Ship runs when Pay ends with declined')
  })

  it('has no entry when there is nothing to route to', () => expect(routeEntries([], 'failure')).toEqual([]))
})

describe('routedText', () => {
  it('says what the arrow does and where', () => {
    expect(routedText('failure', choice())).toBe('Arrow added in checkout: Ship runs when Pay ends with failure.')
  })
})

describe('the live results beside the rules in the editor', () => {
  const t = tried({
    extracts: [
      { name: 'token', found: true, value: 'abc', note: '' },
      { name: 'id', found: false, value: '', note: 'nothing matched at $.id' },
      { name: 'blank', found: true, value: '', note: '' },
    ],
    outcomes: [
      { name: 'expired', rule: 'status == 401', verdict: 'misses', note: 'status was 200', routes: [] },
      { name: 'success', rule: '', verdict: 'matches', note: '', routes: [] },
    ],
  })

  it('says what an extraction takes now, or why it takes nothing', () => {
    // Before: the Extract tab said only what the last send took, and nothing for a row written after it.
    expect(extractLive(t, 0, 'token')).toMatchObject({ state: 'ok', text: 'abc' })
    expect(extractLive(t, 1, 'id')).toMatchObject({ state: 'none', text: 'no match' })
    expect(extractLive(t, 1, 'id')?.title).toContain('nothing matched at $.id')
    expect(extractLive(t, 2, 'blank')?.text).toBe('(empty)')
  })

  it('says nothing for a row the response was not tried with', () => {
    expect(extractLive(t, 0, 'renamed')).toBeNull()
    expect(extractLive(t, 5, 'token')).toBeNull()
    expect(extractLive(t, 0, '  ')).toBeNull()
    expect(extractLive(null, 0, 'token')).toBeNull()
  })

  it('says whether an outcome holds for this response, with what the rule saw when it does not', () => {
    expect(outcomeChip(t, 0, 'expired')).toMatchObject({ mark: '✗', text: 'no match' })
    expect(outcomeChip(t, 0, 'expired')?.title).toContain('status was 200')
    expect(outcomeChip(t, 1, 'success')).toMatchObject({ mark: '✓', text: 'matches' })
    expect(outcomeChip(t, 1, 'other')).toBeNull()
    expect(outcomeChip(undefined, 0, 'x')).toBeNull()
  })
})
