import { describe, expect, it } from 'vitest'
import { changedCount, changedInputs, deltaWords, dockRows, filterDockRows, firstChangedLeaf, firstDifferenceWords, pickStep, rerunWords, suggestCheck, variableCount, variableView, type DiffLine, type InspectedStep, type StepInspection, type ValueRow } from './runinspect'

const step = (id: string, status: string, startMs: number, durationMs: number, baseStatus = 'passed', baseStartMs = startMs, baseDurationMs = durationMs, changed = false): InspectedStep => ({
  id, status, failed: ['failed', 'error', 'aborted'].includes(status), startMs, durationMs, baseStatus, baseStartMs, baseDurationMs, changed,
})

const steps = [
  step('login', 'passed', 0, 212, 'passed', 0, 198),
  step('list', 'passed', 212, 143, 'passed', 198, 151, true),
  step('create', 'failed', 355, 486, 'passed', 349, 301, true),
  step('pay', 'skipped', 0, 0, 'passed', 650, 412),
]

describe('the run dock rows', () => {
  it('Given a baseline When rows are made Then each ran step has a bar, a ghost tick and how much slower it was', () => {
    // Before: the Timeline showed this run's bars only, so a step that got slower looked like any other.
    const rows = dockRows(steps, true)

    expect(rows[2]).toMatchObject({ id: 'create', mark: '✗', ran: true, duration: '486 ms', delta: '+185 ms', slower: true, changed: true })
    expect(rows[2].ghostAt).toBeGreaterThan(rows[2].left)
    expect(rows[0].delta).toBe('same')
    expect(rows[0].changed).toBe(false)
  })

  it('Given a step that did not run When rows are made Then it has no bar, no tick and says so', () => {
    const pay = dockRows(steps, true)[3]

    expect(pay).toMatchObject({ ran: false, width: 0, ghostAt: null, duration: 'not run', delta: '' })
  })

  it('Given compare is off When rows are made Then nothing is read against the baseline', () => {
    const rows = dockRows(steps, false)

    expect(rows.every((r) => r.ghostAt === null && r.delta === '' && !r.changed)).toBe(true)
  })

  it('Given the baseline ran longer When rows are made Then the axis covers it, so a ghost tick is never off the end', () => {
    const rows = dockRows([step('a', 'passed', 0, 100, 'passed', 0, 900)], true)

    expect(rows[0].ghostAt).toBe(100)
    expect(rows[0].width).toBeCloseTo(11.1, 0)
  })

  it('Given no run length at all When rows are made Then it does not divide by zero', () => {
    const rows = dockRows([step('a', 'passed', 0, 0, '', 0, 0)], true)

    expect(rows[0].left).toBe(0)
    expect(Number.isFinite(rows[0].width)).toBe(true)
  })
})

describe('how much longer a step took', () => {
  it('should call under 40 ms the same and word the rest', () => {
    expect(deltaWords(120, 100)).toEqual({ text: 'same', slower: false })
    expect(deltaWords(1500, 500)).toEqual({ text: '+1.0 s', slower: true })
    expect(deltaWords(100, 340)).toEqual({ text: '−240 ms', slower: false })
  })
})

describe('the steps to list', () => {
  it('should filter to the failed steps, or the failed and the changed ones', () => {
    const rows = dockRows(steps, true)

    expect(filterDockRows(rows, 'all')).toHaveLength(4)
    expect(filterDockRows(rows, 'failed').map((r) => r.id)).toEqual(['create'])
    expect(filterDockRows(rows, 'changed').map((r) => r.id)).toEqual(['list', 'create'])
  })

  it('should open on the selected step, else the failed one, else the first', () => {
    expect(pickStep(steps, 'list', { step: 'create' })).toBe('list')
    expect(pickStep(steps, 'elsewhere', { step: 'create' })).toBe('create')
    expect(pickStep(steps, '', undefined)).toBe('login')
    expect(pickStep([], '', undefined)).toBe('')
  })
})

describe('the step the inspector shows when the canvas is clicked', () => {
  // Before: a click on the empty canvas cleared the selection, and the dock first showed no step and then fell back to the failed (or
  // first) one. The selection is not cleared any more (the canvas only closes the box of the step), so the dock keeps the step.
  it('should keep showing the selected step: the canvas never lets go of it', () => {
    expect(pickStep(steps, 'list', { step: 'create' })).toBe('list')
    expect(pickStep(steps, 'list', undefined)).toBe('list')
  })

  it('should fall back to the failed step, else the first, only when no step of the run is selected', () => {
    expect(pickStep(steps, '', { step: 'create' })).toBe('create')
    expect(pickStep(steps, 'not-in-this-run', undefined)).toBe('login')
  })
})

describe('the first difference in words', () => {
  const first = { step: 'list', what: 'received' as const, text: 'it got something else back', lines: [], failing: false }

  it('should name the step and the baseline run', () => {
    expect(firstDifferenceWords(first, 'passed · 17:02:11')).toBe('The first difference from the last green run (passed · 17:02:11) is in list: it got something else back.')
  })

  it('should say nothing before the failing step differs when it is the first one', () => {
    const words = firstDifferenceWords({ ...first, step: 'create', failing: true }, 'run 40')

    expect(words).toBe('create is the first step that differs from the last green run (run 40): it got something else back. Nothing before it does.')
  })
})

describe('editing a variable for a re-run', () => {
  const inputs = [
    { name: 'first_sku', value: 'TEE-XL', readers: ['create'] },
    { name: 'coupon', value: 'WELCOME10', readers: ['create'] },
  ]

  it('should keep only the variables whose text the person changed', () => {
    // Before: a re-run from a step read every variable as the last run left it.
    expect(changedInputs(inputs, { first_sku: 'MUG-01', coupon: 'WELCOME10' })).toEqual({ first_sku: 'MUG-01' })
    expect(changedInputs(inputs, {})).toEqual({})
    expect(changedInputs(inputs, { other: 'x' })).toEqual({})
  })

  it('should say what the re-run was, with and without a change', () => {
    expect(rerunWords('create', { first_sku: 'MUG-01' })).toBe('Re-run from create with first_sku = MUG-01.')
    expect(rerunWords('create', {})).toBe('Re-run from create, nothing changed.')
  })
})


// The lines of an outputs diff as the Go side sends them: both runs' lines laid over each other.
const lines = (...rows: [DiffLine['kind'], string][]): DiffLine[] => rows.map(([kind, text]) => ({ kind, text }))
const row = (name: string, value: string, before: string, changed: boolean): ValueRow => ({ name, value, before, hadBefore: true, changed, gone: false })

describe('a check offered at the first difference', () => {
  it('Given a stock that was positive and is zero When a check is suggested Then it asks for it to stay positive', () => {
    // Before: the inspector found the step that began the trouble and left it to the person to write the rule.
    const got = suggestCheck(
      lines(['same', '{'], ['same', '  "body": ['], ['same', '    {'], ['del', '      "stock": 38'], ['add', '      "stock": 0'], ['same', '    }'], ['same', '  ],'], ['same', '  "status": 200'], ['same', '}']),
    )

    expect(got).toEqual({ line: 'body[0].stock > 0', why: 'stock was 38 and is 0' })
  })

  it('Given a flag or a status word that changed Then the check pins what the green run had', () => {
    const flag = suggestCheck(lines(['same', '{'], ['del', '  "body": { "ok": true }'], ['add', '  "body": { "ok": false }'], ['same', '}']))
    const word = suggestCheck(lines(['same', '{'], ['same', '  "body": {'], ['del', '    "state": "active"'], ['add', '    "state": "blocked"'], ['same', '  }'], ['same', '}']))

    expect(flag?.line).toBe('body.ok == true')
    expect(word?.line).toBe('body.state == "active"')
  })

  it('Given a price, an id, a time or a header that changed Then nothing is suggested: pinning it would fail on every later run', () => {
    const price = suggestCheck(lines(['same', '{'], ['del', '  "body": { "total": 39.8 }'], ['add', '  "body": { "total": 59.7 }'], ['same', '}']))
    const id = suggestCheck(lines(['same', '{'], ['same', '  "body": {'], ['del', '    "order_id": "a"'], ['add', '    "order_id": "b"'], ['same', '  }'], ['same', '}']))
    const header = suggestCheck(lines(['same', '{'], ['same', '  "headers": {'], ['del', '    "X-Mode": "a"'], ['add', '    "X-Mode": "b"'], ['same', '  }'], ['same', '}']))

    expect([price, id, header]).toEqual([null, null, null])
  })

  it('Given lines that are not JSON or nothing changed Then there is no suggestion and no error', () => {
    expect(suggestCheck(lines(['same', 'plain text']))).toBeNull()
    expect(suggestCheck(lines(['same', '{'], ['same', '  "status": 200'], ['same', '}']))).toBeNull()
    expect(suggestCheck([])).toBeNull()
  })

  it('Given a changed status code Then the check asks for the one the green run got', () => {
    const got = suggestCheck(lines(['same', '{'], ['del', '  "status": 200'], ['add', '  "status": 404'], ['same', '}']))

    expect(got?.line).toBe('status == 200')
  })

  it('firstChangedLeaf reads objects and lists in order and skips what only one side has', () => {
    expect(firstChangedLeaf({ a: 1, b: { c: [1, 2] } }, { a: 1, b: { c: [1, 3] }, extra: 1 })).toEqual({ path: 'b.c[1]', before: 2, after: 3 })
    expect(firstChangedLeaf({ a: 1 }, { a: 1 })).toBeNull()
  })
})

describe('the Variables tab of a step', () => {
  const ended = [{ name: 'order_id', before: 'o-1', after: 'o-3', hadBefore: true, hadAfter: true }]
  const detail = (hasVars: boolean): StepInspection => ({ sent: [], received: [], checks: [], problems: [], vars: [row('coupon', '', 'SAVE20', true), row('token', '••••••', '••••••', false)], hasVars, sentFull: false, hasRequest: false, outcomes: [], extracted: [] })

  it('Given the run kept variables at the step When the tab is built Then it lists them as the step left them', () => {
    // Before: only the variables at the end of the run were compared, so a value overwritten later was invisible.
    const view = variableView(detail(true), ended)

    expect(view.scope).toBe('step')
    expect(view.rows.map((r) => r.name)).toEqual(['coupon', 'token'])
    expect(changedCount(view.rows)).toBe(1)
  })

  it('Given a run saved before steps kept variables Then the end-of-run variables stand in and the tab says so', () => {
    const view = variableView(detail(false), ended)

    expect(view.scope).toBe('end')
    expect(view.rows).toEqual([{ name: 'order_id', value: 'o-3', before: 'o-1', hadBefore: true, changed: true, gone: false }])
  })

  it('Given no baseline Then the tab has no count', () => {
    expect(variableCount(variableView(detail(true), ended), false)).toBeUndefined()
    expect(variableCount(variableView(detail(true), ended), true)).toBe(1)
  })
})
